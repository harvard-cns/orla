-- +goose Up

CREATE TABLE stages (
    id                TEXT PRIMARY KEY,
    backend           TEXT NOT NULL DEFAULT '',
    reasoning_effort  TEXT NOT NULL DEFAULT '',
    labels            JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    capture_io        BOOLEAN NOT NULL DEFAULT false
);

CREATE TABLE backends (
    name                    TEXT PRIMARY KEY,
    endpoint                TEXT NOT NULL,
    model_id                TEXT,
    api_key_env_var         TEXT NOT NULL DEFAULT '',
    max_concurrency         INTEGER NOT NULL DEFAULT 1
                              CHECK (max_concurrency >= 1),
    rate_per_second         DOUBLE PRECISION,
    quality                 DOUBLE PRECISION,
    kind                    TEXT NOT NULL DEFAULT 'llm'
                              CHECK (kind IN ('llm', 'tool')),
    tool_kind               TEXT,
    input_cost_per_mtoken   DOUBLE PRECISION,
    output_cost_per_mtoken  DOUBLE PRECISION,
    rates                   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    cost_source             TEXT,
    cache_read_cost_per_mtoken DOUBLE PRECISION
);

CREATE TABLE completion_records (
    completion_id     TEXT PRIMARY KEY,
    stage_id          TEXT NOT NULL,
    workflow_run      TEXT,
    backend           TEXT NOT NULL,
    status            TEXT NOT NULL,
    prompt_tokens     INTEGER,
    completion_tokens INTEGER,
    usage             JSONB NOT NULL DEFAULT '{}'::jsonb,
    tool_kind         TEXT,
    latency_ms        INTEGER,
    cost_usd          DOUBLE PRECISION,
    tags              JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    mapping           TEXT NOT NULL DEFAULT '',
    cached_tokens     INTEGER
);
CREATE INDEX idx_completion_stage_time
    ON completion_records(stage_id, created_at DESC);
CREATE INDEX idx_completion_workflow
    ON completion_records(workflow_run) WHERE workflow_run IS NOT NULL;
CREATE INDEX idx_completion_mapping_time
    ON completion_records(mapping, created_at DESC);

CREATE TABLE feedback (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    completion_id TEXT NOT NULL,
    stage_id      TEXT NOT NULL,
    workflow_run  TEXT,
    rating        DOUBLE PRECISION,
    labels        JSONB NOT NULL DEFAULT '[]'::jsonb,
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_feedback_completion ON feedback(completion_id);
CREATE INDEX idx_feedback_stage_time ON feedback(stage_id, created_at DESC);

CREATE TABLE mapping_variants (
    name        TEXT NOT NULL,
    stage_id    TEXT NOT NULL,
    backend     TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (name, stage_id)
);

CREATE TABLE completion_io (
    completion_id    TEXT PRIMARY KEY,
    workflow_run     TEXT,
    stage_id         TEXT NOT NULL,
    request_content  TEXT,
    response_content TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_completion_io_workflow
    ON completion_io(workflow_run) WHERE workflow_run IS NOT NULL;

CREATE TABLE scheduler_policy (
    id          BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    url         TEXT NOT NULL DEFAULT '',
    timeout_ms  INTEGER NOT NULL DEFAULT 50,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO scheduler_policy (id) VALUES (true);

CREATE TABLE cost_policy (
    id                   BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    refresh_interval_ms  INTEGER NOT NULL DEFAULT 60000
                           CHECK (refresh_interval_ms > 0),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO cost_policy (id) VALUES (true);

CREATE TABLE stage_mapper (
    id          BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    url         TEXT NOT NULL DEFAULT '',
    timeout_ms  INTEGER NOT NULL DEFAULT 50,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO stage_mapper (id) VALUES (true);

-- +goose Down
DROP TABLE stage_mapper, cost_policy, scheduler_policy, completion_io,
    mapping_variants, feedback, completion_records, backends, stages;
