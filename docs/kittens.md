# Run an agent in a kitten

Use a kitten to install an agent harness, run it, and keep its files between commands. You can also checkpoint the filesystem and start another kitten from the checkpoint.

## Connect to a worker

Set up an [OpenSandbox server](https://github.com/alibaba/OpenSandbox/tree/main/server) with the Docker backend for local development. Use a trusted worker and client for this setup. For a shared service, provision tenant isolation and per-user access controls before admitting users.

Install the CLI from the Orla checkout.

```bash
go install ./cmd/orlactl
```

Set the address of your OpenSandbox server. Use a hostname and port.

```bash
export OPEN_SANDBOX_DOMAIN=localhost:8080
```

Select HTTP for a loopback server. Use HTTPS for a remote deployment.

```bash
export OPEN_SANDBOX_PROTOCOL=http
```

For an authenticated server, set `OPEN_SANDBOX_API_KEY` to its access key. Use your inference provider's credentials separately inside your agent setup.

## Run a harness

Create a persistent kitten with Python. Save its ID to reconnect later.

```bash
kitten=$(orlactl kitten create --image python:3.12-slim)
```

Install Pydantic AI inside the kitten.

```bash
orlactl kitten exec "$kitten" -- python -m pip install pydantic-ai-slim
```

Run an agent with the Pydantic AI test model. The example works without an inference account and writes the result to disk.

```bash
orlactl kitten exec "$kitten" -- python -c '
from pathlib import Path
from pydantic_ai import Agent
from pydantic_ai.models.test import TestModel

agent = Agent(TestModel(custom_output_text="kitten online"))
result = agent.run_sync("Report status")
Path("/tmp/agent-result").write_text(result.output)
print(result.output)
'
```

For your own agent, use an image containing its code and dependencies. Pass its usual launch command to `orlactl kitten exec`. To send inference requests through Orla, configure the harness with an Orla proxy URL reachable from the worker and a stage header.

For example, if your image includes a Python agent at `/app/agent.py`, export its endpoint and credential locally. Pass those variables by name for the invocation.

```bash
orlactl kitten exec --env OPENAI_BASE_URL --env OPENAI_API_KEY "$kitten" -- python /app/agent.py
```

## Checkpoint and restore

Request a checkpoint after your agent has saved its session and finished writing files.

```bash
snapshot=$(orlactl kitten checkpoint "$kitten")
```

Check the snapshot state. Wait for the snapshot to become ready before restoring.

```bash
orlactl kitten checkpoint-status "$snapshot"
```

Create a second kitten from the saved filesystem on the same server.

```bash
restored=$(orlactl kitten create --snapshot "$snapshot")
```

Read the result from the restored kitten.

```bash
orlactl kitten exec "$restored" -- cat /tmp/agent-result
```

Delete the restored kitten when you finish.

```bash
orlactl kitten rm "$restored"
```

Delete the original kitten to release its resources.

```bash
orlactl kitten rm "$kitten"
```

Delete the checkpoint to release its storage.

```bash
orlactl kitten rm-checkpoint "$snapshot"
```
