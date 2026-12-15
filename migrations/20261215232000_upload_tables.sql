-- +goose Up
-- Tables loaded from uploaded files into an uploads data source. The data
-- itself lives in DuckDB files in the data directory.
CREATE TABLE upload_tables (
    data_source_id  uuid        NOT NULL REFERENCES data_sources (id) ON DELETE CASCADE,
    table_name      text        NOT NULL,
    -- Name of the last file loaded into the table, as uploaded.
    file_name       text        NOT NULL,
    format          text        NOT NULL CHECK (format IN ('csv', 'parquet', 'xlsx')),
    row_count       bigint      NOT NULL,
    created_by      text        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    -- The table is dropped after this time; NULL keeps it.
    expires_at      timestamptz,
    PRIMARY KEY (data_source_id, table_name)
);

CREATE INDEX upload_tables_expires ON upload_tables (expires_at) WHERE expires_at IS NOT NULL;

-- +goose Down
DROP TABLE upload_tables;
