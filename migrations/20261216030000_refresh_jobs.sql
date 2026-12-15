-- Scheduled cache warming and materialisation (issue #52). Admin-controlled;
-- see internal/schedule.

-- +goose Up
CREATE TABLE refresh_jobs (
    id             uuid        PRIMARY KEY,
    -- The administrator who created it. Materialisation runs as them.
    owner_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    kind           text        NOT NULL CHECK (kind IN ('cache_warm', 'materialise')),
    target_kind    text        NOT NULL CHECK (target_kind IN ('question')),
    target_id      uuid        NOT NULL REFERENCES content_items (id) ON DELETE CASCADE,
    cron           text        NOT NULL CHECK (char_length(cron) BETWEEN 9 AND 100),
    timezone       text        NOT NULL CHECK (char_length(timezone) BETWEEN 1 AND 64),
    enabled        boolean     NOT NULL DEFAULT true,
    -- cache_warm: whose cached results are refreshed (each evaluated as that
    -- user) and how long the refreshed result lives.
    warm_user_ids  uuid[]      NOT NULL DEFAULT '{}',
    cache_ttl_minutes integer  NOT NULL DEFAULT 0 CHECK (cache_ttl_minutes BETWEEN 0 AND 1440),
    -- materialise: the uploads data source and table that receive the result,
    -- and how many days a table is kept after its last refresh (0 keeps it).
    dest_source_id uuid        REFERENCES data_sources (id) ON DELETE CASCADE,
    dest_table     text        NOT NULL DEFAULT '' CHECK (dest_table = '' OR dest_table ~ '^[a-z_][a-z0-9_]{0,62}$'),
    retention_days integer     NOT NULL DEFAULT 0 CHECK (retention_days BETWEEN 0 AND 3650),
    next_run_at    timestamptz,
    last_run_at    timestamptz,
    -- ok, partial or failed; last_detail is a short code or count, never data.
    last_status    text        NOT NULL DEFAULT '' CHECK (last_status IN ('', 'ok', 'partial', 'failed')),
    last_detail    text        NOT NULL DEFAULT '',
    last_rows      bigint,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (kind <> 'materialise' OR (dest_source_id IS NOT NULL AND dest_table <> '')),
    CHECK (kind <> 'cache_warm' OR cardinality(warm_user_ids) BETWEEN 1 AND 50)
);
CREATE INDEX refresh_jobs_due_idx ON refresh_jobs (next_run_at) WHERE enabled;
CREATE INDEX refresh_jobs_target_idx ON refresh_jobs (target_id);

-- +goose Down
DROP TABLE refresh_jobs;
