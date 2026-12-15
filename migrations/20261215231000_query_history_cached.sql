-- +goose Up
-- Whether the result came from the query result cache instead of the source.
ALTER TABLE query_history ADD COLUMN cached boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE query_history DROP COLUMN cached;
