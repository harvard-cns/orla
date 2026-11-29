# ReAct tool loop

Use PydanticAI to run a tool-calling loop through one Orla stage. The agent
asks for catalog prices, receives the results, then calculates the total.
PydanticAI manages the loop and limits the number of model and tool calls.

## Setup

Start Orla and register a Chat Completions backend with function tool support.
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
