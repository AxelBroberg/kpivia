-- Content foundation (issue #40): collections, a generic content item base
-- (questions now, dashboards later) and an immutable version history. See
-- internal/content.
--
-- Access to collections and items is granted through resource_grants
-- (resource types "collection" and the item kind, for example "question").
-- Items inherit the grants of their collection and its ancestors.

-- +goose Up
CREATE TABLE collections (
    id          uuid        PRIMARY KEY,
    parent_id   uuid        REFERENCES collections (id) ON DELETE RESTRICT,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    created_by  text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (parent_id IS DISTINCT FROM id)
);

-- Sibling names are unique, ignoring case; the nil UUID stands for the root.
CREATE UNIQUE INDEX collections_sibling_name_key
    ON collections (coalesce(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name));
CREATE INDEX collections_parent_idx ON collections (parent_id);
CREATE INDEX collections_name_trgm_idx ON collections USING gin (name gin_trgm_ops);

CREATE TABLE content_items (
    id             uuid        PRIMARY KEY,
    kind           text        NOT NULL CHECK (kind ~ '^[a-z][a-z0-9_]{0,31}$'),
    -- NULL places the item at the root, where only its owner and admins
    -- (through their own grants) see it.
    collection_id  uuid        REFERENCES collections (id) ON DELETE RESTRICT,
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    description    text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    -- The current definition; every save also stores it in content_versions.
    definition     jsonb       NOT NULL,
    version        integer     NOT NULL DEFAULT 1,
    created_by     text        NOT NULL DEFAULT '',
    updated_by     text        NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    search         tsvector    GENERATED ALWAYS AS (
        setweight(to_tsvector('simple', name), 'A') || setweight(to_tsvector('simple', description), 'B')
    ) STORED
);

CREATE INDEX content_items_collection_idx ON content_items (collection_id, kind);
CREATE INDEX content_items_search_idx ON content_items USING gin (search);
CREATE INDEX content_items_name_trgm_idx ON content_items USING gin (name gin_trgm_ops);

CREATE TABLE content_versions (
    item_id     uuid        NOT NULL REFERENCES content_items (id) ON DELETE CASCADE,
    version     integer     NOT NULL,
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    definition  jsonb       NOT NULL,
    comment     text        NOT NULL DEFAULT '',
    -- Set when this version restored an earlier one.
    restored_from integer,
    created_by  text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, version)
);

-- +goose Down
DROP TABLE content_versions;
DROP TABLE content_items;
DROP TABLE collections;
