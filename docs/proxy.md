# Inference proxy

Send `X-Orla-Stage` to route a model request through a stage. Use the other [identity tags](concepts.md#identity-tags) to associate requests with a workflow run or mapping variant.

## Inference formats

For native backends, prefix the provider model name as shown below. Use a Chat Completions endpoint for model IDs with other prefixes or no prefix.

- **OpenAI Chat Completions.** Send `POST /v1/chat/completions`. For OpenAI, register `https://api.openai.com/v1` as the backend endpoint.
- **OpenAI Responses.** Send `POST /v1/responses`. For native support, use `openai-responses:` with `https://api.openai.com/v1`.
- **Anthropic Messages.** Send `POST /v1/messages`. For native support, use `anthropic-messages:` with `https://api.anthropic.com`. To count tokens, send `POST /v1/messages/count_tokens` to a stage mapped to a native backend with token-counting support. You get completion records for generation calls only.
- **Gemini GenerateContent.** Send `POST /v1beta/models/{model}:generateContent`. For streaming, send `POST /v1beta/models/{model}:streamGenerateContent?alt=sse`. For native support, use `gemini-generate-content:` with `https://generativelanguage.googleapis.com/v1beta`.

We use Bifrost to translate between formats on the Responses, Anthropic, and Gemini routes. Use native backends for provider-specific tools.

For Chat Completions and Responses, you can use `metadata["orla.stage"]` in place of the stage header. For an unmapped stage, specify a backend name as the request model. With Gemini, put the model in the URL. For feedback, use the response body’s `id` for Chat Completions. Use the `X-Orla-Completion-ID` response header for Responses, Anthropic Messages, or Gemini.

Use HTTP to create or stream a response. For chained turns, map the stage to an `openai-responses:` backend. Keep all turns on the same upstream account.

- **Codex.** Set the provider's `base_url` to `http://127.0.0.1:8081/v1`. Use `wire_api = "responses"` with `supports_websockets = false`. Set `capabilities.remote_compaction` to `"unsupported"`. Add `X-Orla-Stage` to `http_headers`. [Codex configuration reference](https://learn.chatgpt.com/docs/config-file/config-reference)
- **Claude Code.** Set `ANTHROPIC_BASE_URL=http://127.0.0.1:8081`. Set `ANTHROPIC_CUSTOM_HEADERS='X-Orla-Stage: claude-code'`. Map that stage to an Anthropic backend. Use your gateway credential for `ANTHROPIC_AUTH_TOKEN`. For a loopback-only instance, use a placeholder token. [Claude Code environment variables](https://code.claude.com/docs/en/env-vars)

## Request handling

Send one JSON object with `Content-Type: application/json`. You receive 415 for an unsupported content type or 413 if you exceed `ORLA_MAX_REQUEST_BYTES`. The default limit is 10 MB. With Chat Completions, include at least one message. You receive 400 if you omit the stage or if we cannot resolve a backend.

We create a stage record the first time you use its name. To select a backend for a request, we check these sources in order.

1. An override for the stage in the variant you select with `X-Orla-Mapping`.
2. A valid decision from the [dynamic stage mapper](#dynamic-stage-mapper).
3. The stage's saved backend.
4. The backend name you passed as the request model.

Chat Completions and Responses also accept `metadata["orla.mapping"]` if you omit the variant header. Set instructions in the harness. You can set `reasoning_effort` on the stage.

## Streaming

Set `"stream": true` for Chat Completions, Responses, or Anthropic Messages. Use the streaming route for Gemini. We hold the backend's concurrency slot until the stream ends or we close it after a disconnect.

For Chat Completions, read the selected backend name from `model` in the response or in each chunk. The last server-sent event carries `[DONE]`.

## Completion records

We record each dispatched generation or tool call in `completion_records`. Use `X-Orla-Workflow-Run` to group calls and `X-Orla-Tag-*` to add labels. Chat Completions and Responses also accept `metadata["orla.workflow_run"]`.

Read completion records with `GET /api/v1/stages/{id}/completions`. Each record includes the backend, variant, status, latency, and any reported usage. Compare costs by variant with `GET /api/v1/costs`.

## Dynamic stage mapper

Configure an HTTP mapper to choose a backend per request. Use `--url` for its decision endpoint. Set `--timeout-ms` to bound how long we wait for a decision.

```bash
orlactl stage mapper set --url http://mapper:8091/v1/map --timeout-ms 50
```

Read the active mapper settings.

```bash
orlactl stage mapper show
```

Clear the mapper settings to return to static routing.

```bash
orlactl stage mapper disable
```

We send a POST with the stage, tags, current backend, and compatible candidates. Each candidate includes the scheduler state and the live price if available. The following request offers one candidate.

```json
{
  "stage": "research",
  "tags": {"tenant": "acme"},
  "current": "qwen-local",
  "candidates": [
    {
      "name": "qwen-local",
      "quality": 0.9,
      "input_cost_per_mtoken": 0.09,
      "output_cost_per_mtoken": 0.29,
      "queue_depth": 2,
      "in_flight": 1,
      "capacity": 64,
      "circuit": "closed"
    }
  ]
}
```

Return the name of an offered backend. Return an empty string to decline.

```json
{"backend": "qwen-local"}
```

We use the normal fallback order after a decline, timeout, error, or invalid choice. Check `orla_stage_mapper_decisions_total{outcome}` for decision outcomes.

## Dynamic cost sources

Set `cost_source` on an LLM backend to supply live input and output rates. Serve a GET response with finite, nonnegative prices in USD per million tokens. For example, the following response lists a rate of USD 0.09 for input and USD 0.29 for output.

```json
{"input_cost_per_mtoken": 0.09, "output_cost_per_mtoken": 0.29}
```

We poll every 60 seconds by default. To change the interval to 30 seconds, use `--refresh-interval`.

```bash
orlactl costs policy set --refresh-interval 30s
```

We use the last valid price after a failed poll. Check `orla_cost_price_age_seconds{backend}` for stale prices. Clear `cost_source` to return to the registered rates on the next poll. Set `cache_read_cost_per_mtoken` to price cached input tokens separately. Otherwise, we use the input rate for those tokens.

## Per-stage request and response capture

Enable capture for a specific stage. Replace `STAGE` with the stage name. Use `off` in place of `on` to stop capturing new calls.

```bash
orlactl stage capture STAGE on
```

Read captured calls with `GET /api/v1/workflows/{run}/completions`. We keep the raw request body and the response JSON for non-streaming calls. For streams, we store the concatenated assistant text. See [Storage](storage.md#tables) for access and retention.

## Errors and metrics

For Chat Completions, read the error message and type from the OpenAI error object. The following example shows a missing stage.

```json
{"error": {"message": "stage is required (set X-Orla-Stage or metadata.orla.stage)", "type": "invalid_request_error"}}
```

For scheduler rejections, check `orla_scheduler_rejections_total{backend, reason}`. These calls fail before dispatch.

- `unknown_backend` returns 502. We use `backend="unregistered"` for the metric label.
- `circuit_open` returns 503 with a `Retry-After` header.
- `canceled` and `deadline_exceeded` return 408.
- `wrong_kind` and `internal_error` return 500.

Use `orla_requests_total` for dispatched calls. Use `orla_request_body_too_large_total{route}` for requests that exceed Orla's body limit. Use `orla_tool_cost_anomaly_total{backend}` to find tool calls that report costs over USD 1,000.
