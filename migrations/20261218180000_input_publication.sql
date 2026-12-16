-- Publishing input tables to the semantic layer (ADR-0026): a table can be
-- mirrored into a table of an uploads data source, where models, policies and
-- dashboards treat it like any other source table. Owned by internal/input.

-- +goose Up
ALTER TABLE input_tables
    ADD COLUMN publish_source_id uuid REFERENCES data_sources (id) ON DELETE SET NULL,
    ADD COLUMN publish_table     text CHECK (publish_table IS NULL OR publish_table ~ '^[a-z][a-z0-9_]{0,62}$'),
    -- Bumped by every change of rows or columns; the publisher compares it
    -- with published_seq to find tables whose copy is stale.
    ADD COLUMN change_seq        bigint      NOT NULL DEFAULT 0,
    ADD COLUMN published_seq     bigint      NOT NULL DEFAULT 0,
    ADD COLUMN published_at      timestamptz,
    ADD COLUMN publish_error     text        NOT NULL DEFAULT '' CHECK (length(publish_error) <= 500);

CREATE INDEX input_tables_stale_idx ON input_tables (change_seq) WHERE publish_source_id IS NOT NULL;

-- +goose Down
DROP INDEX input_tables_stale_idx;
ALTER TABLE input_tables
    DROP COLUMN publish_error, DROP COLUMN published_at, DROP COLUMN published_seq,
    DROP COLUMN change_seq, DROP COLUMN publish_table, DROP COLUMN publish_source_id;
