-- Query history (issue #24): one row per execution, for the SQL editor's
-- history and usage analytics. Security-relevant facts (who ran what,
-- outcome) also go to the tamper-evident audit log; this table is the
-- convenient, prunable copy.

-- +goose Up
CREATE TABLE query_history (
    id              uuid        PRIMARY KEY,
    -- The caller: a user or service account ID, or "anonymous".
    principal       text        NOT NULL,
    data_source_id  uuid        REFERENCES data_sources (id) ON DELETE SET NULL,
    sql_text        text        NOT NULL,
    -- SHA-256 of the SQL text, hex; groups identical queries.
    sql_hash        text        NOT NULL,
    status          text        NOT NULL CHECK (status IN ('success', 'failure', 'cancelled', 'timeout')),
    row_count       bigint      NOT NULL DEFAULT 0,
    truncated       boolean     NOT NULL DEFAULT false,
    duration_ms     bigint      NOT NULL DEFAULT 0,
    error           text        NOT NULL DEFAULT '',
    started_at      timestamptz NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX query_history_principal_started ON query_history (principal, started_at DESC);
CREATE INDEX query_history_source_started ON query_history (data_source_id, started_at DESC);

-- +goose Down
DROP TABLE query_history;
