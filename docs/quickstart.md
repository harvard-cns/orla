# Quickstart

Register a model backend, send a request with a stage, and change its routing without editing your agent.

## Prerequisites

- Go 1.26.10 or later
- A running Postgres 14+ instance with an [empty database](storage.md#migrations) for Orla
- An OpenAI API key for the example backend
- [uv](https://docs.astral.sh/uv/) to run the Python example

## 1. Install the daemon

Install the latest published version of Orla.

```bash
go install github.com/harvard-cns/orla/cmd/orla@latest
```

To build from source, clone the repository.

```bash
git clone https://github.com/harvard-cns/orla
```

Enter the checkout.

```bash
cd orla
```

Build the daemon into `bin/orla`. Use `./bin/orla` to run this build.

```bash
go build -o bin/orla ./cmd/orla
```

Build the control-plane CLI into `bin/orlactl`.

```bash
go build -o bin/orlactl ./cmd/orlactl
```

## 2. Start the daemon

Set your Postgres connection string. Substitute the credentials and name of your empty database.

```bash
export ORLA_DATABASE_URL="postgres://user:pass@localhost:5432/orla?sslmode=disable"
```

Set your API key in the shell that will run Orla. Substitute your own key.

```bash
export OPENAI_API_KEY="replace-with-your-key"
```

Start the daemon. Expect structured logs on stderr. Use `ORLA_LISTEN_ADDRESS` to choose an address other than the default `localhost:8081`.

```bash
orla serve
```

From another terminal, check that you can reach the daemon.

```bash
curl http://localhost:8081/healthz
```

Check readiness to verify that the daemon can also reach Postgres.

```bash
curl http://localhost:8081/readyz
```

## 3. Register a backend

A backend is one inference endpoint. Send this POST to register the endpoint with Orla. Set `max_concurrency` to cap the number of concurrent calls.

```bash
curl -X POST http://localhost:8081/api/v1/backends \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "gpt-4o",
    "endpoint": "https://api.openai.com/v1",
    "model_id": "openai:gpt-4o",
    "api_key_env_var": "OPENAI_API_KEY",
    "max_concurrency": 8,
    "quality": 0.9,
    "rate_per_second": 10
  }'
```

Use `api_key_env_var` to name the environment variable you set before starting the daemon.

Register a second backend the same way if you want to compare results.

## 4. Map a stage to a backend

Use a stage to label an LLM call by purpose. Send this PUT to map the `planning` stage to `gpt-4o`.

```bash
curl -X PUT http://localhost:8081/api/v1/stages/planning \
  -H 'Content-Type: application/json' \
  -d '{"backend": "gpt-4o"}'
```

You can also create a stage with your first inference request. Set `X-Orla-Stage: planning` and use a registered backend name in the request's `model` field.

## 5. Send a chat completion through orla

Save this example as `agent.py`. Set the base URL to Orla and pass the stage name in `X-Orla-Stage`. Use the placeholder key for a local daemon.

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8081/v1",
    api_key="anything",
)

resp = client.chat.completions.create(
    model="ignored",
    messages=[{"role": "user", "content": "Explain how to write a deterministic unit test."}],
    extra_headers={"X-Orla-Stage": "planning"},
)
print(resp.choices[0].message.content)
print("resolved backend:", resp.model)
print("completion ID:", resp.id)
```

Run the script with the OpenAI Python package. Expect an answer, the selected backend name, and a completion ID.

```bash
uv run --with openai python agent.py
```

## 6. Submit feedback

Use a model judge, a task outcome, or a user rating to score the output. Send this POST with the completion ID from the response and your rating.

```bash
curl -X POST http://localhost:8081/v1/feedback \
  -H 'Content-Type: application/json' \
  -d '{
    "completion_id": "chatcmpl-abc",
    "stage_id": "planning",
    "rating": 0.8
  }'
```

Use a number from 0 to 1 for `rating`. Use higher values for better results. Expect HTTP 202.

## 7. Inspect results and change the mapping

Read the 50 most recent completions for the stage.

```bash
curl 'http://localhost:8081/api/v1/stages/planning/completions?limit=50'
```

Read the most recent feedback. Use `completion_id` to match the ratings to completions.

```bash
curl 'http://localhost:8081/api/v1/stages/planning/feedback?limit=50'
```

Read aggregate metrics by backend.

```bash
curl 'http://localhost:8081/api/v1/stages/planning/metrics'
```

Send a PATCH request to change the mapping. Use the name of a backend you registered.

```bash
curl -X PATCH http://localhost:8081/api/v1/stages/planning \
  -H 'Content-Type: application/json' \
  -d '{"backend": "gpt-4o-mini"}'
```

Send another request on the `planning` stage to use the new backend.

## What to read next

- [`docs/concepts.md`](concepts.md) for the model behind stages, backends, and the feedback loop.
- [Inference proxy](proxy.md) for Chat Completions and the other [supported formats](proxy.md#inference-formats).
- [`docs/storage.md`](storage.md) for the Postgres schema your mapper reads from.
- [ReAct tool loop](../examples/react/README.md) for a Pydantic Deep Agents example with stage routing.
