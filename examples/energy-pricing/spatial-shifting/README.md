# Regional electricity pricing

Replay a recorded workload against five-minute electricity prices from
four grid regions. Compare one policy that chooses the cheapest healthy
region per call with four policies that each use a fixed region.

## Run

Start Orla with an empty database using the [quickstart](../../../docs/quickstart.md).
The experiment registers simulated backends. Use a disposable Orla instance
because the experiment sets its dynamic stage mapper and price refresh interval.

Start each service in its own terminal. Start the price service on port 9100.

```bash
just prices
```

Start the simulated Chat Completions backend on port 9200. It returns the
recorded token counts.

```bash
just backend
```

Start the stage mapper on port 8092.

```bash
just mapper
```

Replay one question at the first price interval. Set `QUESTIONS` to the sample
size. Set `STRIDE` to the number of price intervals to advance at each step.

```bash
QUESTIONS=1 STRIDE=100000 just run
```

For the full example, run with defaults of 1,560 questions and a stride of one.

```bash
just run
```

Expect an estimated cost for each policy and a breakdown of the regions that
served dynamic calls.

## Configuration

- `CONCURRENCY` defaults to 16 parallel requests.
- `TRACE` defaults to the [recorded workload](../data/workload.jsonl).
- `ORLA_API` defaults to `http://localhost:8081`. `ORLA_BASE_URL` defaults to `http://localhost:8081/v1`.
- `PRICE_URL` defaults to `http://127.0.0.1:9100`.
- `SIM_URL` defaults to `http://127.0.0.1:9200/v1`.
- `MAPPER_URL` defaults to `http://127.0.0.1:8092/v1/map`.

## Result

In the recorded 13-hour window, we estimated USD 0.002258 for price-aware
routing. Louisiana was the cheapest fixed region at USD 0.002610.
Price-aware routing reduced estimated electricity costs by 13.5%.

We replay the same token counts under every policy. The energy per token
values are assumptions. The estimate excludes model latency and data
residency constraints.
