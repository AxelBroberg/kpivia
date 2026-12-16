-- Incremental extracts (issue #136, ADR-0010): what a generation was built
-- from and whether it was a full load, so a refresh can decide between a
-- delta and a full reload.

-- +goose Up
-- Fingerprint of the extraction query and strategy columns; a generation
-- built from a different definition is never extended.
ALTER TABLE extract_generations ADD COLUMN definition_hash text NOT NULL DEFAULT '';
-- False for a generation made by appending or upserting onto its predecessor.
ALTER TABLE extract_generations ADD COLUMN full_refresh boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE extract_generations DROP COLUMN full_refresh;
ALTER TABLE extract_generations DROP COLUMN definition_hash;
