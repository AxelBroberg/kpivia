-- User attributes for row-level data policies (issue #32), for example
-- region = [EU, US]. Managed by administrators through the authz module;
-- the semantic layer reads them through authz.Service.PolicyContext.

-- +goose Up
CREATE TABLE user_attributes (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        text        NOT NULL CHECK (key ~ '^[a-z][a-z0-9_]{0,62}$'),
    "values"   text[]      NOT NULL CHECK (cardinality("values") BETWEEN 1 AND 100
                                           AND array_position("values", NULL) IS NULL),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

COMMENT ON TABLE user_attributes IS 'Attributes of users that row-level data policies compare against.';

-- +goose Down
DROP TABLE user_attributes;
