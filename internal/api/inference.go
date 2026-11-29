package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maximhq/bifrost/core/providers/anthropic"
	"github.com/maximhq/bifrost/core/providers/gemini"
	"github.com/maximhq/bifrost/core/providers/openai"
	"github.com/maximhq/bifrost/core/schemas"
	oa "github.com/openai/openai-go"
	"github.com/openai/openai-go/shared"

	"github.com/harvard-cns/orla/internal/backends"
	"github.com/harvard-cns/orla/internal/provider"
	"github.com/harvard-cns/orla/internal/scheduler"
)

type inferenceFormat int

const (
	responsesFormat inferenceFormat = iota
	messagesFormat
	countTokensFormat
	geminiFormat
)

type inferenceRequest struct {
	params   *schemas.BifrostResponsesRequest
	model    string
	metadata shared.Metadata
	stream   bool
}

func (f inferenceFormat) decode(ctx *schemas.BifrostContext, r *http.Request, body []byte) (inferenceRequest, error) {
	switch f {
	case messagesFormat, countTokensFormat:
		var wire anthropic.AnthropicMessageRequest
		if err := json.Unmarshal(body, &wire); err != nil {
			return inferenceRequest{}, err
		}
		if len(wire.Messages) == 0 {
			return inferenceRequest{}, errors.New("messages is required")
		}
		return inferenceRequest{
			params: wire.ToBifrostResponsesRequest(ctx),
			model:  wire.Model,
			stream: f == messagesFormat && wire.IsStreamingRequested(),
		}, nil
	case geminiFormat:
		var wire gemini.GeminiGenerationRequest
		if err := json.Unmarshal(body, &wire); err != nil {
			return inferenceRequest{}, err
		}
		model, operation, ok := strings.Cut(chi.URLParam(r, "operation"), ":")
		if !ok || model == "" || (operation != "generateContent" && operation != "streamGenerateContent") {
			return inferenceRequest{}, errors.New("expected a model and generateContent or streamGenerateContent")
		}
		wire.Model = model
		return inferenceRequest{
			params: wire.ToBifrostResponsesRequest(ctx),
			model:  model,
			stream: operation == "streamGenerateContent",
		}, nil
	default:
		var wire openai.OpenAIResponsesRequest
		if err := json.Unmarshal(body, &wire); err != nil {
			return inferenceRequest{}, err
		}
		metadata := shared.Metadata{}
		if wire.Metadata != nil {
			for _, key := range []string{metaStage, metaWorkflowRun, metaMapping} {
				if value, ok := (*wire.Metadata)[key].(string); ok {
					metadata[key] = value
				}
			}
		}
		return inferenceRequest{
			params:   wire.ToBifrostResponsesRequest(ctx),
			model:    wire.Model,
			metadata: metadata,
			stream:   wire.IsStreamingRequested(),
		}, nil
	}
}

func (h *proxyHandler) serveInference(format inferenceFormat) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeBodyError(w, err)
			return
		}
		ctx, cancel := schemas.NewBifrostContextWithCancel(r.Context())
		defer cancel()
		req, err := format.decode(ctx, r, body)
		if err != nil {
			format.writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		params := req.params.Params
		if params != nil && params.Background != nil && *params.Background {
			format.writeError(w, http.StatusBadRequest, "background responses are unsupported")
			return
		}
		var compatible func(*backends.Backend) bool
		chained := params != nil && (params.PreviousResponseID != nil || params.Conversation != nil)
		switch {
		case chained:
			compatible = func(b *backends.Backend) bool { return provider.BackendProtocol(b) == provider.OpenAIResponses }
		case format == countTokensFormat:
			compatible = func(b *backends.Backend) bool { return provider.BackendProtocol(b) != provider.ChatCompletions }
		}

		rc := extractRequestContext(r, req.metadata)
		stage, backendName, status, err := h.resolveStage(r.Context(), rc, req.model, body, compatible)
		if err != nil {
			format.writeError(w, status, err.Error())
			return
		}

		backend, release, err := h.deps.Scheduler.Acquire(r.Context(), backendName, scheduler.RequestInfo{
			Stage: rc.Stage, Model: req.model, Tags: rc.Tags,
		})
		if err != nil {
			status, err := schedulerFailure(w, err, backendName, h.deps.Metrics)
			format.writeError(w, status, err.Error())
			return
		}
		defer release()
		configured, ok := backend.(interface {
			Bifrost() *provider.BifrostBackend
		})
		if !ok {
			status, err := schedulerFailure(w, scheduler.ErrWrongKind, backendName, h.deps.Metrics)
			format.writeError(w, status, err.Error())
			return
		}
		upstream := configured.Bifrost()
		switch {
		case chained && upstream.Protocol != provider.OpenAIResponses:
			format.writeError(w, http.StatusBadRequest, "response chaining requires an openai-responses backend")
			return
		case format == countTokensFormat && upstream.Protocol == provider.ChatCompletions:
			format.writeError(w, http.StatusBadRequest, "token counting requires a native upstream backend")
			return
		}

		req.params.Provider = upstream.Upstream.GetProviderKey()
		if req.params.Provider == schemas.Anthropic {
			if betas := r.Header.Values(anthropic.AnthropicBetaHeader); len(betas) != 0 {
				ctx.SetValue(schemas.BifrostContextKeyPassthroughHeaders, map[string][]string{anthropic.AnthropicBetaHeader: betas})
			}
		}
		req.params.Model = upstream.Model
		req.params.Fallbacks = nil
		if stage.ReasoningEffort != "" {
			if req.params.Params == nil {
				req.params.Params = &schemas.ResponsesParameters{}
			}
			if req.params.Params.Reasoning == nil {
				req.params.Params.Reasoning = &schemas.ResponsesParametersReasoning{}
			}
			req.params.Params.Reasoning.Effort = &stage.ReasoningEffort
		}

		if format == countTokensFormat {
			count, upstreamErr := upstream.Upstream.CountTokens(ctx, upstream.Key, req.params)
			h.reportInferenceOutcome(r, backendName, upstreamErr)
			if upstreamErr != nil {
				format.writeUpstreamError(w, upstreamErr)
				return
			}
			writeJSON(w, http.StatusOK, anthropic.AnthropicCountTokensResponse{InputTokens: count.InputTokens})
			return
		}

		started := time.Now()
		id := uuid.NewString()
		w.Header().Set("X-Orla-Completion-ID", id)
		var usage *schemas.ResponsesResponseUsage
		var captured string
		var upstreamErr *schemas.BifrostError
		if req.stream {
			usage, captured, upstreamErr = format.streamResponse(w, ctx, upstream, req.params, rc.CaptureIO, cancel)
		} else {
			var response *schemas.BifrostResponsesResponse
			response, upstreamErr = upstream.Upstream.Responses(ctx, upstream.Key, req.params)
			if upstreamErr == nil {
				usage = response.Usage
				var output any
				switch format {
				case messagesFormat:
					output = anthropic.ToAnthropicResponsesResponse(ctx, response)
				case geminiFormat:
					output = gemini.ToGeminiResponsesResponse(response)
				default:
					output = response.WithDefaults()
				}
				if rc.CaptureIO {
					data, _ := json.Marshal(output)
					captured = string(data)
				}
				writeJSON(w, http.StatusOK, output)
			} else {
				format.writeUpstreamError(w, upstreamErr)
			}
		}
		h.reportInferenceOutcome(r, backendName, upstreamErr)
		h.recordInference(rc, backendName, id, started, usage, captured, upstreamErr != nil || r.Context().Err() != nil)
	}
}

func (h *proxyHandler) reportInferenceOutcome(r *http.Request, backend string, failure *schemas.BifrostError) {
	if err := r.Context().Err(); err != nil {
		h.deps.Scheduler.ReportOutcome(backend, err)
	} else if failure != nil {
		h.deps.Scheduler.ReportOutcome(backend, &oa.Error{StatusCode: upstreamInferenceStatus(failure)})
	} else {
		h.deps.Scheduler.ReportOutcome(backend, nil)
	}
}

func (h *proxyHandler) recordInference(rc *requestContext, backend, id string, started time.Time, usage *schemas.ResponsesResponseUsage, captured string, failed bool) {
	latency := int(time.Since(started) / time.Millisecond)
	in := completionInputs{completionID: id, rc: rc, backend: backend, status: "success", latencyMs: &latency, responseContent: captured}
	if failed {
		in.status = "error"
	}
	if usage != nil {
		var cached int
		if usage.InputTokensDetails != nil {
			cached = usage.InputTokensDetails.CachedReadTokens
		}
		in.promptTokens = &usage.InputTokens
		in.completionTokens = &usage.OutputTokens
		in.cachedTokens = &cached
		in.costUSD = h.computeLLMCost(backend, usage.InputTokens, usage.OutputTokens, cached, id)
	}
	h.recordCompletion(&in)
	h.emitMetrics(rc.Stage, backend, in.status, latency)
}

func (f inferenceFormat) streamResponse(w http.ResponseWriter, ctx *schemas.BifrostContext, upstream *provider.BifrostBackend, req *schemas.BifrostResponsesRequest, capture bool, cancel func()) (*schemas.ResponsesResponseUsage, string, *schemas.BifrostError) {
	stream, err := upstream.Upstream.ResponsesStream(ctx, func(_ *schemas.BifrostContext, result *schemas.BifrostResponse, err *schemas.BifrostError) (*schemas.BifrostResponse, *schemas.BifrostError) {
		return result, err
	}, nil, upstream.Key, req)
	if err != nil {
		f.writeUpstreamError(w, err)
		return nil, "", err
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	var usage *schemas.ResponsesResponseUsage
	var captured strings.Builder
	var geminiState *gemini.BifrostToGeminiStreamState
	if f == geminiFormat {
		geminiState = gemini.NewBifrostToGeminiStreamState()
	}
	connected := true
	for chunk := range stream {
		if !connected {
			continue
		}
		if chunk.BifrostError != nil {
			err = chunk.BifrostError
			event, output := f.errorEvent(err)
			connected = writeInferenceEvent(w, event, output) == nil
		} else if response := chunk.BifrostResponsesStreamResponse; response != nil {
			if response.Response != nil && response.Response.Usage != nil {
				usage = response.Response.Usage
			}
			if capture && response.Type == schemas.ResponsesStreamResponseTypeOutputTextDelta && response.Delta != nil {
				captured.WriteString(*response.Delta)
			}
			if response.Type == schemas.ResponsesStreamResponseTypeError || response.Type == schemas.ResponsesStreamResponseTypeFailed {
				err = &schemas.BifrostError{}
			}
			connected = f.writeStreamChunk(w, ctx, response, geminiState) == nil
		}
		if !connected {
			cancel()
		}
	}
	return usage, captured.String(), err
}

func (f inferenceFormat) writeStreamChunk(w http.ResponseWriter, ctx *schemas.BifrostContext, response *schemas.BifrostResponsesStreamResponse, state *gemini.BifrostToGeminiStreamState) error {
	switch f {
	case messagesFormat:
		for _, event := range anthropic.ToAnthropicResponsesStreamResponse(ctx, response) {
			if err := writeInferenceEvent(w, string(event.Type), event); err != nil {
				return err
			}
		}
	case geminiFormat:
		if event := gemini.ToGeminiResponsesStreamResponse(response, state); event != nil {
			return writeInferenceEvent(w, "", event)
		}
	default:
		if event := response.WithDefaults(); event != nil {
			return writeInferenceEvent(w, string(event.Type), event)
		}
	}
	return nil
}

func writeInferenceEvent(w http.ResponseWriter, event string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if event != "" {
		if _, err = fmt.Fprintf(w, "event: %s\n", event); err != nil {
			return err
		}
	}
	if _, err = fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}

func upstreamInferenceStatus(err *schemas.BifrostError) int {
	if err.StatusCode != nil && *err.StatusCode >= 400 && *err.StatusCode < 500 {
		return *err.StatusCode
	}
	return http.StatusBadGateway
}

func (f inferenceFormat) writeUpstreamError(w http.ResponseWriter, err *schemas.BifrostError) {
	f.writeError(w, upstreamInferenceStatus(err), err.GetErrorString())
}

func (f inferenceFormat) writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, f.errorResponse(status, message))
}

func (f inferenceFormat) errorResponse(status int, message string) any {
	kind := errorType(status)
	switch f {
	case messagesFormat, countTokensFormat:
		switch status {
		case http.StatusUnauthorized:
			kind = "authentication_error"
		case http.StatusForbidden:
			kind = "permission_error"
		}
		return anthropic.ToAnthropicChatCompletionError(&schemas.BifrostError{Error: &schemas.ErrorField{Type: &kind, Message: message}})
	case geminiFormat:
		return gemini.ToGeminiError(&schemas.BifrostError{StatusCode: &status, Error: &schemas.ErrorField{Message: message}})
	default:
		return errorEnvelope{Error: errorBody{Type: kind, Message: message}}
	}
}

func (f inferenceFormat) errorEvent(err *schemas.BifrostError) (string, any) {
	status := upstreamInferenceStatus(err)
	message := err.GetErrorString()
	switch f {
	case responsesFormat:
		return "error", &schemas.BifrostResponsesStreamResponse{
			Type: schemas.ResponsesStreamResponseTypeError, Message: &message,
		}
	case geminiFormat:
		return "", f.errorResponse(status, message)
	default:
		return "error", f.errorResponse(status, message)
	}
}
