# Storage

Use one Postgres database for backend registrations, stage mappings, completion records, and feedback. See the [schema baseline](../internal/storage/migrations/0010_init.sql) for column definitions, defaults, and indexes.

## Connection

Set `ORLA_DATABASE_URL` to your Postgres connection string. Use the SSL settings required by your provider. For local development, see the [quickstart](quickstart.md).

- `ORLA_DB_MAX_OPEN_CONNS` caps the size of the connection pool. The default is 20.
- `ORLA_DB_CONN_MAX_LIFETIME` sets the maximum connection lifetime. The default is 30 minutes.

## Migrations

Use an empty Postgres database when you first run this version. We use Goose to apply `0010_init.sql` at startup.

If you have a database from an earlier version, create a separate database and point `ORLA_DATABASE_URL` at it. Register your backends again and recreate your stage mappings. Keep your old database if you need its completion history or feedback. Copy any saved stage instructions you still use into your harness.

## Writes

- **Control plane.** We write stage and backend records synchronously. You receive confirmation after the write commits.
- **Data plane.** We buffer completion records and feedback. By default, we flush up to 100 rows per batch or after 100 ms. When the buffer is full, we drop the write and increment a Prometheus counter.

## Tables

- **`stages`.** Configure the backend, reasoning effort, capture status, and labels for each stage. Use `labels` to keep additional mapper state in JSON.
- **`backends`.** Register a model or tool endpoint. Use the model ID prefix to select an [inference format](proxy.md#inference-formats). Set per-token prices for models or resource rates for tools. Set `max_concurrency` and optionally `rate_per_second` to limit calls per Orla instance.
- **`mapping_variants`.** Store one override per stage and variant. Use a variant to compare a candidate mapping with the live mapping.
- **`completion_records`.** Read status, latency, and cost for dispatched calls. For model calls, read the input, cached input, and output token counts when available. For tool calls, read `usage` and `tool_kind`. Use `tags` for caller-supplied labels and `mapping` to group calls by variant.
- **`completion_io`.** Read captured request and response bodies for stages with capture enabled. Join to completion metadata by `completion_id`. We write the two records independently because capture is best-effort. For streams, we keep the concatenated assistant text.
- **`feedback`.** Join ratings to completion records by `completion_id`. You can submit several ratings for one completion.
- **`scheduler_policy`, `cost_policy`, and `stage_mapper`.** Keep the active scheduler configuration, cost refresh interval, and dynamic mapper configuration.

## Mapper queries

Use the API for [recent completions, feedback, and aggregate metrics](concepts.md#feedback-and-routing-changes). For a direct SQL query, join ratings to the backend, cost, and latency recorded for each completion. Bind `$1` to a stage ID and `$2` to the earliest feedback timestamp you want to include.

```sql
SELECT f.rating, c.backend, c.cost_usd, c.latency_ms
FROM feedback f
JOIN completion_records c USING (completion_id)
WHERE c.stage_id = $1 AND f.created_at > $2;
```

### Read-only access

Create a login for a mapper that queries Postgres directly. Substitute a password before running the statement.

```sql
CREATE ROLE orla_reader LOGIN PASSWORD '...';
```

Grant access to the Orla database. Substitute your database name for `orla`.

```sql
GRANT CONNECT ON DATABASE orla TO orla_reader;
```

Connect to the Orla database before granting access to its schema.

```sql
GRANT USAGE ON SCHEMA public TO orla_reader;
```

Grant read access to the tables your mapper needs for routing and metrics.

```sql
GRANT SELECT ON stages, backends, mapping_variants, completion_records, feedback TO orla_reader;
```

Grant access to captured bodies separately if the mapper needs to read them.

```sql
GRANT SELECT ON completion_io TO orla_reader;
```

## Multiple instances and retention

You can point multiple Orla instances at the same Postgres database. Size backend concurrency and rate limits for each instance. For example, two instances configured with a concurrency limit of 4 can send up to 8 calls to that backend at once.

Set your own retention policy for completion records, captured bodies, and feedback. Orla keeps those records until you remove them.
