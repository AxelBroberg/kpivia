-- Row- and column-level data policies of the semantic layer
-- (internal/semantic, #32). All policies form one document, validated and
-- replaced as a whole, so a set of related policies never applies half-way.

-- +goose Up
CREATE TABLE semantic_policies (
    id         smallint    PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- a single row
    definition jsonb       NOT NULL,
    version    integer     NOT NULL DEFAULT 1 CHECK (version > 0),
    updated_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE semantic_policies IS 'Current row and column policies of the semantic layer (internal/semantic).';

CREATE TABLE semantic_policy_versions (
    version    integer     PRIMARY KEY,
    definition jsonb       NOT NULL,
    created_by uuid,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE semantic_policy_versions IS 'Every saved version of the semantic layer policies.';

-- +goose Down
DROP TABLE semantic_policy_versions;
DROP TABLE semantic_policies;
