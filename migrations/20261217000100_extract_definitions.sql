-- Extract definitions (issue #134, ADR-0010): what to copy from a data source
-- into DuckDB, how often, and how long the copy may be used. Definitions are
-- versioned (every change adds a row to extract_definition_versions) and
-- audited. Generations (migration 20261217000000) belong to a definition.

-- +goose Up
CREATE TABLE extract_definitions (
    id                   uuid        PRIMARY KEY,
    name                 text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    data_source_id       uuid        NOT NULL REFERENCES data_sources (id) ON DELETE CASCADE,
    -- A source table (source_schema, source_table) or a semantic model.
    source_kind          text        NOT NULL CHECK (source_kind IN ('table', 'model')),
    source_schema        text        NOT NULL DEFAULT '' CHECK (char_length(source_schema) <= 200),
    source_table         text        NOT NULL DEFAULT '' CHECK (char_length(source_table) <= 200),
    model_id             uuid        REFERENCES semantic_models (id) ON DELETE CASCADE,
    -- Empty means every column except those denied for everyone.
    columns              text[]      NOT NULL DEFAULT '{}',
    -- Optional filter for partial extracts, a source SQL predicate. Only
    -- managers of the data source can set it; it runs read-only at refresh.
    filter               text        NOT NULL DEFAULT '' CHECK (char_length(filter) <= 4000),
    strategy             text        NOT NULL DEFAULT 'full' CHECK (strategy IN ('full', 'append', 'upsert')),
    -- Strategy settings (watermark column, key columns, lookback, periodic
    -- full refresh); validated by the service, used by issue #136.
    strategy_config      jsonb       NOT NULL DEFAULT '{}',
    cron                 text        NOT NULL CHECK (char_length(cron) BETWEEN 9 AND 100),
    timezone             text        NOT NULL CHECK (char_length(timezone) BETWEEN 1 AND 64),
    -- Optional maintenance window as local "HH:MM" times; refreshes only
    -- start inside it.
    window_start         text        NOT NULL DEFAULT '',
    window_end           text        NOT NULL DEFAULT '',
    max_staleness_seconds integer    NOT NULL CHECK (max_staleness_seconds BETWEEN 60 AND 31536000),
    max_rows             bigint      NOT NULL DEFAULT 0 CHECK (max_rows >= 0),
    max_bytes            bigint      NOT NULL DEFAULT 0 CHECK (max_bytes >= 0),
    -- Delete the extract after this many days without use (0: keep).
    idle_retention_days  integer     NOT NULL DEFAULT 0 CHECK (idle_retention_days BETWEEN 0 AND 3650),
    enabled              boolean     NOT NULL DEFAULT true,
    version              integer     NOT NULL DEFAULT 1,
    -- idle, queued, refreshing or failed; maintained by the refresh pipeline.
    status               text        NOT NULL DEFAULT 'idle' CHECK (status IN ('idle', 'queued', 'refreshing', 'failed')),
    last_error           text        NOT NULL DEFAULT '' CHECK (char_length(last_error) <= 1000),
    refresh_requested_at timestamptz,
    last_refresh_at      timestamptz,
    next_refresh_at      timestamptz,
    last_used_at         timestamptz,
    created_by           uuid,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    CHECK ((source_kind = 'table' AND source_table <> '' AND model_id IS NULL)
        OR (source_kind = 'model' AND model_id IS NOT NULL AND source_table = ''))
);
CREATE UNIQUE INDEX extract_definitions_name_key ON extract_definitions (data_source_id, lower(name));
CREATE INDEX extract_definitions_due_idx ON extract_definitions (next_refresh_at) WHERE enabled;

CREATE TABLE extract_definition_versions (
    extract_id uuid        NOT NULL REFERENCES extract_definitions (id) ON DELETE CASCADE,
    version    integer     NOT NULL,
    definition jsonb       NOT NULL,
    changed_by uuid,
    changed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (extract_id, version)
);

-- Mode per data source or per model: live, extract or auto (ADR-0010).
CREATE TABLE extract_modes (
    scope_kind text        NOT NULL CHECK (scope_kind IN ('data_source', 'model')),
    scope_id   uuid        NOT NULL,
    mode       text        NOT NULL CHECK (mode IN ('live', 'extract', 'auto')),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (scope_kind, scope_id)
);

ALTER TABLE extract_generations
    ADD CONSTRAINT extract_generations_extract_fk FOREIGN KEY (extract_id) REFERENCES extract_definitions (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE extract_generations DROP CONSTRAINT extract_generations_extract_fk;
DROP TABLE extract_modes;
DROP TABLE extract_definition_versions;
DROP TABLE extract_definitions;
