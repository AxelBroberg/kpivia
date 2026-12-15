-- Data source catalogue (issue #23): the tables, columns and keys found by
-- schema sync, with inferred semantic types and personal-data (PII) flags.
-- Admins can override the inferred values; overrides survive later syncs.

-- +goose Up
CREATE TABLE catalog_syncs (
    data_source_id uuid        PRIMARY KEY REFERENCES data_sources (id) ON DELETE CASCADE,
    status         text        NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    error          text        NOT NULL DEFAULT '' CHECK (length(error) <= 2000),
    table_count    integer     NOT NULL DEFAULT 0,
    requested_at   timestamptz NOT NULL DEFAULT now(),
    started_at     timestamptz,
    finished_at    timestamptz
);

CREATE TABLE catalog_tables (
    id             uuid        PRIMARY KEY,
    data_source_id uuid        NOT NULL REFERENCES data_sources (id) ON DELETE CASCADE,
    schema_name    text        NOT NULL,
    table_name     text        NOT NULL,
    kind           text        NOT NULL,
    comment        text        NOT NULL DEFAULT '',
    row_estimate   bigint      NOT NULL DEFAULT -1,
    primary_key    text[]      NOT NULL DEFAULT '{}',
    -- [{"name", "columns", "referencedSchema", "referencedTable", "referencedColumns"}]
    foreign_keys   jsonb       NOT NULL DEFAULT '[]',
    synced_at      timestamptz NOT NULL,
    UNIQUE (data_source_id, schema_name, table_name)
);

CREATE TABLE catalog_columns (
    id                     uuid    PRIMARY KEY,
    table_id               uuid    NOT NULL REFERENCES catalog_tables (id) ON DELETE CASCADE,
    name                   text    NOT NULL,
    position               integer NOT NULL,
    database_type          text    NOT NULL,
    type                   text    NOT NULL,
    nullable               boolean NOT NULL,
    comment                text    NOT NULL DEFAULT '',
    -- Inferred by schema sync from names and types.
    semantic_type          text    NOT NULL DEFAULT '',
    pii                    boolean NOT NULL DEFAULT false,
    -- Set by admins; NULL means "use the inferred value".
    semantic_type_override text,
    pii_override           boolean,
    UNIQUE (table_id, name)
);

-- +goose Down
DROP TABLE catalog_columns;
DROP TABLE catalog_tables;
DROP TABLE catalog_syncs;
