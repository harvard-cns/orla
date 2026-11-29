# ReAct tool loop

Use Pydantic Deep Agents to run a tool-calling loop through one Orla stage. The agent
asks for catalog prices, receives the results, then calculates the total.
We use `create_deep_agent` for the loop and keep its in-memory task list
available. Orla handles routing and usage records.

See the [Pydantic Deep Agents article](https://pydantic.dev/articles/pydantic-deep-agents)
for the framework overview.

## Setup

Use Python 3.11.5 or later. Start Orla and register a Chat Completions backend with function tool support.
Follow the [quickstart](../../docs/quickstart.md) for both steps.

Map the `catalog` stage to your backend. The command uses `gpt-4o`, the backend
name from the quickstart. Substitute your registered name if needed.

```bash
orlactl stage map catalog gpt-4o
```

Run the agent from this directory with the locked dependencies.

```bash
uv run --locked run.py
```

Expect a total of $7.00, a workflow run ID, and one completion ID per model
call. Use the completion IDs to [submit feedback](../../docs/quickstart.md#6-submit-feedback).

We send `X-Orla-Stage: catalog` on every call. We also send the same
`X-Orla-Workflow-Run` value throughout the loop. Set `ORLA_BASE_URL` if your
daemon uses an address other than `http://localhost:8081/v1`.
