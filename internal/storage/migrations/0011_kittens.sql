-- +goose Up
CREATE TABLE kittens (
    name text PRIMARY KEY,
    sandbox_id text UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE kitten_sessions (
    kitten text REFERENCES kittens(name) ON DELETE CASCADE,
    id text NOT NULL,
    program text NOT NULL,
    tty boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (kitten, id)
);
CREATE TABLE kitten_checkpoints (
    kitten text REFERENCES kittens(name) ON DELETE CASCADE,
    id text PRIMARY KEY,
    comment text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
-- +goose Down
DROP TABLE kitten_checkpoints, kitten_sessions, kittens;
