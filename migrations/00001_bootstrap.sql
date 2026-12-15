-- Bootstrap: extensions used by later features and a singleton row that
-- identifies this installation. Nothing domain-specific belongs here.

-- +goose Up
-- pg_trgm backs fuzzy search over content names (ADR-0002). It is a trusted
-- extension, so a non-superuser with CREATE on the database can install it.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE kpivia_instance (
    -- Always true: the primary key plus check constraint allow one row only.
    singleton   boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    instance_id uuid        NOT NULL DEFAULT gen_random_uuid(),
    created_at  timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE kpivia_instance IS 'One row identifying this Kpivia installation.';

INSERT INTO kpivia_instance DEFAULT VALUES;

-- +goose Down
DROP TABLE kpivia_instance;
DROP EXTENSION IF EXISTS pg_trgm;
