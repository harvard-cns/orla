# HotpotQA distractor pipeline

Answer [HotpotQA](https://hotpotqa.github.io/) questions using the supplied passages.
The example uses three stages with structured outputs.

- `select` picks passages.
- `hop` reasons over the selected passages and drafts an answer.
- `answer` produces the final short answer.

Follow the [quickstart](../../docs/quickstart.md) to register a Chat Completions
backend that supports JSON Schema outputs. Substitute your backend name for
`gpt-4o` in the mapping commands if needed.

Map the passage selection stage.

```bash
orlactl stage map select gpt-4o
```

Map the reasoning stage.

```bash
orlactl stage map hop gpt-4o
```

Map the final answer stage.

```bash
orlactl stage map answer gpt-4o
```

Run the first 10 validation questions. The first run loads the dataset. Expect
exact match, token F1, and token totals in the report. We submit the answer's
F1 score as feedback for each completion.

```bash
uv run --locked run.py
```

Inspect aggregate results by backend for the `hop` stage.

```bash
curl 'http://localhost:8081/api/v1/stages/hop/metrics'
```

Set `N` to change the sample size. Use `all` for the full validation split.
Set `CONCURRENCY` to change the default of four concurrent questions.
Set `ORLA_MAX_TOKENS` to change the per-call output limit from 2048. Set
`ORLA_API` and `ORLA_BASE_URL` if you use a different daemon address.

We save completed questions in `trace.jsonl` so you can resume. Use a new
`TRACE` path when comparing a different stage mapping. The report covers answer
accuracy. The official benchmark also scores supporting facts.
