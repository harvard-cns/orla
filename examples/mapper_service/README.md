# Dynamic stage mapper

Choose the healthy backend with the lowest input price. Use an empty backend
name to decline if no healthy candidate has a price. Orla then uses the saved
stage mapping.

Start the mapper service on port 8091.

```bash
just run
```

Follow the [quickstart](../../docs/quickstart.md) to start Orla. Register at least
two backends with different input prices to compare routing decisions. Set
`--url` to the mapper endpoint and `--timeout-ms` to its decision deadline.

```bash
orlactl stage mapper set --url http://127.0.0.1:8091/v1/map --timeout-ms 50
```

Send a staged inference request and inspect the backend in the response. Clear
the mapper configuration to return to static routing.

```bash
orlactl stage mapper disable
```

See the [mapper contract](../../docs/proxy.md#dynamic-stage-mapper) for the
request fields and metrics.
