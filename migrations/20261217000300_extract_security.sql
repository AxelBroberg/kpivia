-- Extract security and retention (issue #139, ADR-0010): the columns a
-- generation actually stores (columns denied to everyone are never
-- extracted) and the erasure marker set by the GDPR hook.

-- +goose Up
ALTER TABLE extract_generations ADD COLUMN stored_columns text[] NOT NULL DEFAULT '{}';
COMMENT ON COLUMN extract_generations.stored_columns IS 'Source columns held by the generation; empty for generations made before this was recorded (treated as all columns).';

-- Set when data was erased at the source: the extract is not served until a
-- full refresh that started after this time has replaced its data, and the
-- old generations are then destroyed without a grace period.
ALTER TABLE extract_definitions ADD COLUMN erase_requested_at timestamptz;

-- +goose Down
ALTER TABLE extract_definitions DROP COLUMN erase_requested_at;
ALTER TABLE extract_generations DROP COLUMN stored_columns;
