package provider

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/maximhq/bifrost/core/providers/anthropic"
	"github.com/maximhq/bifrost/core/providers/gemini"
	"github.com/maximhq/bifrost/core/providers/openai"
	"github.com/maximhq/bifrost/core/schemas"

	"github.com/harvard-cns/orla/internal/backends"
)

// BifrostBackend uses Orla's registered endpoint and credentials for Bifrost inference.
type BifrostBackend struct {
	name     string
	Model    string
	Upstream schemas.Provider
	Key      schemas.Key
	Protocol Protocol
}

func (b *BifrostBackend) Name() string { return b.name }

type chatBackend struct {
	LLMProvider
	inference func() *BifrostBackend
}

func (b *chatBackend) Bifrost() *BifrostBackend    { return b.inference() }
func (b *BifrostBackend) Bifrost() *BifrostBackend { return b }

// Protocol identifies the upstream API used by a registered backend.
type Protocol string

const (
	ChatCompletions       Protocol = ""
	OpenAIResponses       Protocol = "openai-responses"
	AnthropicMessages     Protocol = "anthropic-messages"
	GeminiGenerateContent Protocol = "gemini-generate-content"
)

// BackendProtocol returns the protocol selected by the registered model ID.
func BackendProtocol(b *backends.Backend) Protocol {
	if b.ModelID != nil {
		prefix, _ := ParseModelID(*b.ModelID)
		switch protocol := Protocol(prefix); protocol {
		case OpenAIResponses, AnthropicMessages, GeminiGenerateContent:
			return protocol
		}
	}
	return ChatCompletions
}

// NewBackend selects the upstream wire protocol from the model ID.
func NewBackend(b *backends.Backend) Backend {
	if b.Kind == backends.KindTool || b.ModelID == nil {
		return NewOpenAI(b)
	}
	protocol := BackendProtocol(b)
	key := os.Getenv(b.APIKeyEnvVar)
	if protocol == ChatCompletions {
		return &chatBackend{
			LLMProvider: NewOpenAI(b),
			inference: sync.OnceValue(func() *BifrostBackend {
				return newBifrostBackend(b, protocol, key)
			}),
		}
	}
	return newBifrostBackend(b, protocol, key)
}

func newBifrostBackend(b *backends.Backend, protocol Protocol, key string) *BifrostBackend {
	_, model := ParseModelID(*b.ModelID)
	endpoint := strings.TrimRight(b.Endpoint, "/")
	config := &schemas.ProviderConfig{NetworkConfig: schemas.NetworkConfig{
		BaseURL:             endpoint,
		AllowPrivateNetwork: true,
		MaxConnsPerHost:     int(b.MaxConcurrency),
	}}
	logger := bifrostLogger{}
	inference := &BifrostBackend{
		name:     b.Name,
		Model:    model,
		Key:      schemas.Key{Value: schemas.SecretVar{Val: key}},
		Protocol: protocol,
	}

	switch protocol {
	case AnthropicMessages:
		config.NetworkConfig.BaseURL = strings.TrimSuffix(endpoint, "/v1")
		inference.Upstream = anthropic.NewAnthropicProvider(config, logger)
	case GeminiGenerateContent:
		inference.Upstream = gemini.NewGeminiProvider(config, logger)
	case OpenAIResponses:
		config.NetworkConfig.BaseURL = strings.TrimSuffix(endpoint, "/v1")
		inference.Upstream = openai.NewOpenAIProvider(config, logger)
	default:
		config.CustomProviderConfig = &schemas.CustomProviderConfig{
			AllowedRequests: &schemas.AllowedRequests{ChatCompletion: true, ChatCompletionStream: true},
			RequestPathOverrides: map[schemas.RequestType]string{
				schemas.ChatCompletionRequest:       endpoint + "/chat/completions",
				schemas.ChatCompletionStreamRequest: endpoint + "/chat/completions",
			},
		}
		inference.Upstream = openai.NewOpenAIProvider(config, logger)
	}
	return inference
}

type bifrostLogger struct{}

func (bifrostLogger) Debug(msg string, args ...any)          { slog.Debug(fmt.Sprintf(msg, args...)) }
func (bifrostLogger) Info(msg string, args ...any)           { slog.Info(fmt.Sprintf(msg, args...)) }
func (bifrostLogger) Warn(msg string, args ...any)           { slog.Warn(fmt.Sprintf(msg, args...)) }
func (bifrostLogger) Error(msg string, args ...any)          { slog.Error(fmt.Sprintf(msg, args...)) }
func (l bifrostLogger) Fatal(msg string, args ...any)        { l.Error(msg, args...) }
func (bifrostLogger) SetLevel(schemas.LogLevel)              {}
func (bifrostLogger) SetOutputType(schemas.LoggerOutputType) {}
func (bifrostLogger) LogHTTPRequest(schemas.LogLevel, string) schemas.LogEventBuilder {
	return schemas.NoopLogEvent
}
