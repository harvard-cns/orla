package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/harvard-cns/orla/internal/backends"
	"github.com/harvard-cns/orla/internal/provider"
	"github.com/harvard-cns/orla/internal/scheduler"
	"github.com/harvard-cns/orla/internal/stages"
)

func TestInference_UsesStageAcrossWireFormats(t *testing.T) {
	const chatReply = `{"id":"chatcmpl-fixture","object":"chat.completion","model":"upstream","created":1,"choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":2,"total_tokens":9}}`
	const responsesReply = `{"id":"resp_fixture","object":"response","model":"upstream","status":"completed","output":[{"type":"message","id":"msg_fixture","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello","annotations":[]}]}],"usage":{"input_tokens":7,"input_tokens_details":{"cached_tokens":2},"output_tokens":2,"total_tokens":9}}`
	const geminiReply = `{"responseId":"gem_fixture","candidates":[{"index":0,"content":{"role":"model","parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":2,"totalTokenCount":9}}`
	const anthReply = `{"id":"msg_fixture","type":"message","role":"assistant","model":"upstream","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":7,"output_tokens":2}}`

	tests := []struct {
		name, path, request, backendModel, upstreamPath, upstreamReply, expected string
		countOnly                                                                bool
	}{
		{"responses", "/v1/responses", `{"model":"unused","input":"hi","instructions":"Harness instructions"}`, "openai-responses:upstream", "/v1/responses", responsesReply, "resp_fixture", false},
		{"claude", "/v1/messages", `{"model":"unused","max_tokens":64,"system":"Harness instructions","messages":[{"role":"user","content":"hi"}]}`, "anthropic-messages:upstream", "/v1/messages", anthReply, "msg_fixture", false},
		{"claude to chat", "/v1/messages", `{"model":"unused","max_tokens":64,"system":"Harness instructions","messages":[{"role":"user","content":"hi"}]}`, "existing-label:upstream", "/v1/chat/completions", chatReply, "hello", false},
		{"gemini", "/v1beta/models/unused:generateContent", `{"systemInstruction":{"parts":[{"text":"Harness instructions"}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, "gemini-generate-content:upstream", "/v1beta/models/upstream:generateContent", geminiReply, "hello", false},
		{"gemini to chat", "/v1beta/models/unused:generateContent", `{"systemInstruction":{"parts":[{"text":"Harness instructions"}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, "existing-label:upstream", "/v1/chat/completions", chatReply, "hello", false},
		{"count tokens", "/v1/messages/count_tokens", `{"model":"unused","system":"Harness instructions","messages":[{"role":"user","content":"hi"}]}`, "anthropic-messages:upstream", "/v1/messages/count_tokens", `{"input_tokens":7}`, `"input_tokens":7`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, tt.upstreamPath, r.URL.Path)
				if tt.name == "responses" {
					assert.Equal(t, "Bearer env.ORLA_TEST_LITERAL", r.Header.Get("Authorization"))
				}
				var body map[string]any
				if assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					if !strings.HasPrefix(tt.upstreamPath, "/v1beta/") {
						assert.Equal(t, "upstream", body["model"])
					}
					assert.Contains(t, fmt.Sprint(body), "Harness instructions")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, tt.upstreamReply)
			}))
			defer upstream.Close()

			endpoint := upstream.URL + "/v1"
			if strings.HasPrefix(tt.upstreamPath, "/v1beta/") {
				endpoint = upstream.URL + "/v1beta"
			}
			srv, sink, _ := inferenceTestServer(t, endpoint, tt.backendModel)
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.request))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(HeaderStage, "agent")
			req.Header.Set(HeaderWorkflowRun, "run")
			w := httptest.NewRecorder()
			srv.Router().ServeHTTP(w, req)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			assert.Contains(t, w.Body.String(), tt.expected)
			if tt.countOnly {
				assert.Empty(t, sink.records())
				return
			}
			require.Len(t, sink.records(), 1)
			rec := sink.records()[0]
			assert.Equal(t, rec.CompletionID, w.Header().Get("X-Orla-Completion-ID"))
			assert.Equal(t, "agent", rec.StageID)
			assert.Equal(t, "run", rec.WorkflowRun)
			assert.Equal(t, "selected", rec.Backend)
			require.NotNil(t, rec.PromptTokens)
			assert.Equal(t, 7, *rec.PromptTokens)
		})
	}
}

func TestInference_StreamKeepsSlotThroughToolCall(t *testing.T) {
	lastFrame := make(chan struct{})
	started := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"id\":\"chatcmpl-fixture\",\"object\":\"chat.completion.chunk\",\"model\":\"upstream\",\"created\":1,\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"id\":\"call_fixture\",\"type\":\"function\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{}\"}}]},\"finish_reason\":null}]}\n\n")
		_ = http.NewResponseController(w).Flush()
		close(started)
		select {
		case <-lastFrame:
		case <-r.Context().Done():
			return
		}
		_, _ = fmt.Fprint(w, "data: {\"id\":\"chatcmpl-fixture\",\"object\":\"chat.completion.chunk\",\"model\":\"upstream\",\"created\":1,\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":2,\"total_tokens\":9}}\n\ndata: [DONE]\n\n")
	}))
	defer upstream.Close()

	srv, sink, sched := inferenceTestServer(t, upstream.URL+"/v1", "existing-label:upstream")
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"unused","input":"hi","stream":true,"tools":[{"type":"function","name":"lookup","parameters":{"type":"object","properties":{}}}]}`)).WithContext(t.Context())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderStage, "agent")
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		srv.Router().ServeHTTP(w, req)
		close(done)
	}()
	select {
	case <-started:
		assert.EqualValues(t, 1, sched.Stats()[0].InFlight)
	case <-done:
		t.Fatalf("stream ended before the upstream request: %s", w.Body.String())
	}
	close(lastFrame)
	<-done
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "response.function_call_arguments")
	assert.Contains(t, w.Body.String(), "call_fixture")
	assert.Contains(t, w.Body.String(), "response.completed")
	require.Len(t, sink.records(), 1)
	assert.Equal(t, "success", sink.records()[0].Status)
	require.NotNil(t, sink.records()[0].PromptTokens)
	assert.Equal(t, 7, *sink.records()[0].PromptTokens)
	assert.Zero(t, sched.Stats()[0].InFlight)
}

func TestInference_StreamsNativeAnthropicToolCall(t *testing.T) {
	events := []string{
		`{"type":"message_start","message":{"id":"msg_fixture","type":"message","model":"upstream","role":"assistant","content":[],"stop_reason":null,"usage":{"input_tokens":7,"output_tokens":0}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_fixture","name":"lookup","input":{}}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"hello\"}"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":4}}`,
		`{"type":"message_stop"}`,
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/messages", r.URL.Path)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range events {
			var frame struct{ Type string }
			if !assert.NoError(t, json.Unmarshal([]byte(event), &frame)) {
				return
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", frame.Type, event)
		}
	}))
	defer upstream.Close()

	srv, sink, _ := inferenceTestServer(t, upstream.URL, "anthropic-messages:upstream")
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{
		"model": "unused", "stream": true, "max_tokens": 64,
		"messages": [{"role":"user","content":"hi"}],
		"tools": [{"name":"lookup","input_schema":{"type":"object"}}]
	}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderStage, "agent")
	w := httptest.NewRecorder()
	srv.Router().ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	for _, item := range []string{"event: message_start", "toolu_fixture", "input_json_delta", "event: message_stop"} {
		assert.Contains(t, w.Body.String(), item)
	}
	records := sink.records()
	require.Len(t, records, 1)
	assert.Equal(t, "success", records[0].Status)
	require.NotNil(t, records[0].PromptTokens)
	assert.Equal(t, 7, *records[0].PromptTokens)
	require.NotNil(t, records[0].CompletionTokens)
	assert.Equal(t, 4, *records[0].CompletionTokens)
}

func inferenceTestServer(t *testing.T, endpoint, model string) (*Server, *recordingSink, *scheduler.Scheduler) {
	t.Helper()
	t.Setenv("ORLA_TEST_BACKEND_KEY", "env.ORLA_TEST_LITERAL")
	stageRegistry := stages.NewFakeRegistry()
	_, err := stageRegistry.GetOrCreate(t.Context(), "agent")
	require.NoError(t, err)
	_, err = stageRegistry.Patch(t.Context(), "agent", stages.PatchRequest{
		Backend: new("selected"),
	})
	require.NoError(t, err)
	sched := scheduler.New(provider.NewBackend, nil)
	sched.Register(&backends.Backend{
		Name: "selected", Kind: backends.KindLLM, Endpoint: endpoint, ModelID: &model, MaxConcurrency: 1,
		APIKeyEnvVar: "ORLA_TEST_BACKEND_KEY",
	})
	t.Cleanup(func() { assert.NoError(t, sched.Shutdown(context.Background())) })

	srv := NewServer(ServerConfig{})
	sink := &recordingSink{}
	RegisterProxyRoutes(srv.Router(), ProxyDeps{Stages: stageRegistry, Scheduler: sched, CompletionSink: sink})
	return srv, sink, sched
}
