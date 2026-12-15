-- Semantic layer models (internal/semantic). One row per model holds its
-- current definition; every saved version is kept for history and rollback.

-- +goose Up
CREATE TABLE semantic_models (
    id          uuid        PRIMARY KEY,             -- UUIDv7, assigned by the application
    name        text        NOT NULL UNIQUE CHECK (name ~ '^[a-z][a-z0-9_]{0,62}$'),
    -- Name of the data source the model reads. Becomes a foreign key once
    -- data sources are stored (workstream C).
    data_source text        NOT NULL,
    definition  jsonb       NOT NULL,
    version     integer     NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by  uuid,
    updated_by  uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE semantic_models IS 'Current definition of each semantic model (internal/semantic).';

CREATE TABLE semantic_model_versions (
    model_id   uuid        NOT NULL REFERENCES semantic_models (id) ON DELETE CASCADE,
    version    integer     NOT NULL,
    definition jsonb       NOT NULL,
    created_by uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (model_id, version)
);

COMMENT ON TABLE semantic_model_versions IS 'Every saved version of each semantic model.';

-- +goose Down
DROP TABLE semantic_model_versions;
DROP TABLE semantic_models;
