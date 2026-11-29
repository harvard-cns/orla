# Stage capture

Run a two-stage question-answering example. Use `retrieve` to gather facts and
`answer` to compose a response. Compare the captured output from the first
stage with the input to the second.

Follow the [quickstart](../../docs/quickstart.md) to register a Chat Completions
backend. Use its name in place of `gpt-4o` if needed.

Map the fact-gathering stage.

```bash
orlactl stage map retrieve gpt-4o
```

Map the answer stage.

```bash
orlactl stage map answer gpt-4o
```

Run the example. Expect an answer, a workflow run ID, and the captured request
and response for each stage.

```bash
uv run --locked run.py
```

Copy the printed workflow run ID in place of `RUN_ID` to read the same records
from the API. Each record has a stage ID, a completion ID, and captured content.

```bash
curl 'http://localhost:8081/api/v1/workflows/RUN_ID/completions'
```

Turn off capture for `retrieve` when you finish inspecting the run.

```bash
orlactl stage capture retrieve off
```

Turn off capture for `answer` too.

```bash
orlactl stage capture answer off
```

Set `ORLA_API` and `ORLA_BASE_URL` if you use a different daemon address.
The defaults are `http://localhost:8081` and `http://localhost:8081/v1`.
Set `ORLA_MAX_TOKENS` to change the output limit from 1024.
