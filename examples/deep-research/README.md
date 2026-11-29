# Deep research

Answer [BrowseComp-Plus](https://github.com/texttron/BrowseComp-Plus) questions
against a fixed document corpus. We use PydanticAI and
[subagents-pydantic-ai](https://pypi.org/project/subagents-pydantic-ai/) for
delegation and per-subagent budgets.

- `research-lead` delegates parts of a question and combines the findings.
- `research-subagent` searches the corpus with BM25 and reads documents by ID.

We send the stage and workflow run ID on every model call. We use each
completion ID to submit feedback based on the final answer.

## Run

Start Orla using the [quickstart](../../docs/quickstart.md). Use a Chat
Completions backend that supports function tools. Set the upstream API key
in the daemon environment before launch.

Start the energy service on port 9300 in a separate terminal.

```bash
just energy
```

Download the corpus and build the local search index. Allow about 1.76 GB for
the corpus cache and 444 MB for the index in `index/`.

```bash
just index
```

Run one question as a smoke test. The runner registers a backend for the energy
profile and maps both stages. It waits for the first live price before inference.

```bash
N=1 just run
```

Expect answer accuracy, document recall, model calls per loop, and estimated
joules and seconds per answer. We append finished questions to `trace.jsonl`
so you can resume. Use a new `TRACE` path to start a separate run.

## Configuration

- `UPSTREAM` defaults to `https://api.openai.com/v1`. Set `UPSTREAM_MODEL` to the provider-prefixed model ID. The default is `openai:gpt-4o-mini`.
- `UPSTREAM_KEY_ENV` names the daemon's key variable. The default is `OPENAI_API_KEY`.
- `ORLA_API` defaults to `http://localhost:8081`. `ORLA_BASE_URL` defaults to `http://localhost:8081/v1`.
- `ENERGY_URL` defaults to `http://127.0.0.1:9300`. `PROFILE` defaults to `hosted-frontier`.
- `N` defaults to 20 questions. `CONCURRENCY` defaults to four concurrent questions.
- `MAX_SUBAGENTS` defaults to four delegations per question. `SUBAGENT_MODE` accepts `async`, `sync`, and `auto`. The default is `async`.
- `LEAD_REQUEST_LIMIT` defaults to 20 model calls. Each subagent gets up to 12 tool calls by default. Set `MAX_TOOL_CALLS` to change that limit.
- `MAX_OUTPUT_TOKENS` defaults to 8192 per model call. `TOP_K` defaults to five search hits. `PAGE_CHARS` defaults to 4000 characters per page.
- `TRACE` defaults to `trace.jsonl`. We omit question and answer text by default. Set `TRACE_PLAINTEXT=1` to include it.

## Measurement

Use [profiles.json](profiles.json) to specify the energy per input and output
token for a serving setup. The bundled values are placeholders. Supply measured
values before using the results as hardware measurements.

We use the energy service to convert joules per token into USD per million
tokens. Orla polls `/price/{profile}` for those prices. The runner reads
`/energy/{profile}` to convert recorded costs back to joules. The estimate
covers inference. It excludes corpus retrieval.

Compare elapsed time per question with summed model latency. Concurrent
subagents can contribute more total model time than the elapsed time of a run.
We score normalized exact match and containment. BrowseComp-Plus uses a model
judge for its official score.
