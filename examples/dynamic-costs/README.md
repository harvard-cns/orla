# Dynamic backend prices

Serve input and output prices in USD per million tokens. Use the base price
during the first half of each period. Use the base price multiplied by
`PEAK_MULTIPLIER` during the second half.

Start the price service on port 9090.

```bash
just run
```

Read the current prices from another terminal. Expect JSON with
`input_cost_per_mtoken` and `output_cost_per_mtoken`.

```bash
curl http://127.0.0.1:9090/
```

Follow the [quickstart](../../docs/quickstart.md) to start Orla and register a
backend. Set its cost source to the price service URL. Replace `gpt-4o` with
your registered backend name if needed.

```bash
curl -X PATCH http://localhost:8081/api/v1/backends/gpt-4o \
  -H 'Content-Type: application/json' \
  -d '{"cost_source":"http://127.0.0.1:9090/"}'
```

Shorten the polling interval to see price changes sooner. Use the
[proxy reference](../../docs/proxy.md#dynamic-cost-sources) for pricing
and fallback behavior.

```bash
orlactl costs policy set --refresh-interval 15s
```

Defaults are USD 0.10 input and USD 0.40 output. Set `INPUT_COST` or
`OUTPUT_COST` to change them. Set `PERIOD` to change the 120-second cycle.
Set `PEAK_MULTIPLIER` to change the default multiplier of 4.
