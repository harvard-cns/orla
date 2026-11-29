# Concepts

Use Orla to route agent inference by stage. A stage labels the purpose of a call. A backend identifies where to send it. A mapping connects the two.

## Stages and backends

Choose stage names that describe the work. For a research agent, use `plan` to choose what to look up, `research` to extract evidence, and `answer` to compose the response.

Register one backend for each inference endpoint you want to use. Give each backend a name, an endpoint URL, a model ID, and a concurrency limit. Supply the name of an environment variable if the endpoint requires an API key. You can also set estimated cost and quality. See the [supported inference formats](proxy.md#inference-formats).

## Mappings

Use `PUT /api/v1/stages/{id}` to replace a stage's configuration. Use `PATCH /api/v1/stages/{id}` to change individual fields. The following stage record maps `research` to the registered backend `qwen3-next-80b`.

```json
{
  "id": "research",
  "backend": "qwen3-next-80b",
  "reasoning_effort": "",
  "capture_io": false,
  "labels": {}
}
```

With a new stage, you can supply a registered backend name in the request's model field. We create the stage on its first request. Once you configure a mapping, subsequent calls can use it without an agent redeploy. We store mappings in Postgres.

## Identity tags

Use these headers to label an inference request. Give related calls the same workflow run ID. Use `X-Orla-Tag-*` for additional labels such as the tenant.

```text
X-Orla-Stage: research
X-Orla-Workflow-Run: run-2026-06-04-abc123
X-Orla-Tag-Tenant: acme-corp
```

For Chat Completions and Responses, pass the following body field if your SDK cannot set a stage header. The key `orla.stage` is a single string.

```json
{"metadata": {"orla.stage": "research"}}
```

Read tags in the `completion_records.tags` column or through the [completion API](proxy.md#completion-records).

## Feedback and routing changes

After a call completes, send a rating to `POST /v1/feedback`. Choose a number from 0 to 1. You can use a task outcome, a human rating, or a model judge. Use the completion ID described in the [proxy reference](proxy.md#inference-formats).

```json
{"completion_id": "chatcmpl-abc", "stage_id": "research", "rating": 0.85}
```

You can submit multiple ratings for one completion. If you run a mapper, use these endpoints to evaluate backends and update stage mappings.

- `GET /api/v1/stages/{id}/completions` for individual calls.
- `GET /api/v1/stages/{id}/feedback` for ratings.
- `GET /api/v1/stages/{id}/metrics` for aggregates by backend.
- `PATCH /api/v1/stages/{id}` to update the mapping.

For example, compare the cost and feedback of two backends. Update the mapping when you find a cheaper backend with comparable ratings. You own that decision in your mapper. You can also configure a [dynamic stage mapper](proxy.md#dynamic-stage-mapper) to choose a backend per request.

## Mapping variants

Use a mapping variant to test alternative backend assignments alongside production. Create or replace a variant with `POST /api/v1/mappings`. Send `X-Orla-Mapping` on test calls. Each listed stage uses its override. Other stages follow their usual routing.

Use `GET /api/v1/mappings/{name}` to read a variant or `DELETE /api/v1/mappings/{name}` to remove it. Compare costs by variant with `GET /api/v1/costs`.

## Capturing stage I/O

Use [stage capture](proxy.md#per-stage-request-and-response-capture) when you need to see the request and response behind a completion. We keep captured content in a separate table so you can manage access and retention independently.

## Operator and developer responsibilities

Developers write the agent and set its instructions. Operators register backends, configure stage mappings, and run any mapper. Use a reverse proxy or service mesh to authenticate callers and authorize access to the control plane at `/api/v1/`. Restrict control-plane writes to operators. See [Security](../SECURITY.md).

Follow the [quickstart](quickstart.md) to register a backend and send your first staged request.
