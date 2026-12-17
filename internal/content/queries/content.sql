-- name: CreateCollection :one
INSERT INTO collections (id, parent_id, name, description, created_by)
VALUES (@id, @parent_id, @name, @description, @created_by)
RETURNING *;

-- name: GetCollection :one
SELECT * FROM collections WHERE id = @id;

-- name: ListCollections :many
SELECT * FROM collections ORDER BY lower(name), id;

-- name: UpdateCollection :one
UPDATE collections
SET parent_id = @parent_id, name = @name, description = @description, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: DeleteCollection :execrows
DELETE FROM collections WHERE id = @id;

-- name: CollectionHasContent :one
SELECT (EXISTS (SELECT 1 FROM collections WHERE parent_id = @id::uuid)
    OR EXISTS (SELECT 1 FROM content_items WHERE collection_id = @id::uuid))::boolean AS has_content;

-- name: CreateItem :one
INSERT INTO content_items (id, kind, collection_id, name, description, definition, created_by, updated_by)
VALUES (@id, @kind, @collection_id, @name, @description, @definition, @actor, @actor)
RETURNING id, kind, collection_id, name, description, definition, version, created_by, updated_by, created_at, updated_at;

-- name: GetItem :one
SELECT id, kind, collection_id, name, description, definition, version, created_by, updated_by, created_at, updated_at
FROM content_items WHERE id = @id AND kind = @kind;

-- name: GetItemForUpdate :one
SELECT id, kind, collection_id, name, description, definition, version, created_by, updated_by, created_at, updated_at
FROM content_items WHERE id = @id AND kind = @kind FOR UPDATE;

-- name: UpdateItem :one
UPDATE content_items
SET name = @name, description = @description, definition = @definition,
    version = version + 1, updated_by = @actor, updated_at = now()
WHERE id = @id
RETURNING id, kind, collection_id, name, description, definition, version, created_by, updated_by, created_at, updated_at;

-- name: MoveItem :one
UPDATE content_items
SET collection_id = @collection_id, updated_at = now()
WHERE id = @id
RETURNING id, kind, collection_id, name, description, definition, version, created_by, updated_by, created_at, updated_at;

-- name: DeleteItem :execrows
DELETE FROM content_items WHERE id = @id AND kind = @kind;

-- name: ListItems :many
-- Summaries of items in one collection (or at the root when @root is true),
-- optionally of one kind. Callers filter by access afterwards.
SELECT id, kind, collection_id, name, description, version, created_by, updated_by, created_at, updated_at
FROM content_items
WHERE (@kind::text = '' OR kind = @kind)
  AND ((@root::boolean AND collection_id IS NULL) OR (NOT @root::boolean AND collection_id = @collection_id))
ORDER BY lower(name), id;

-- name: CreateVersion :exec
INSERT INTO content_versions (item_id, version, name, description, definition, comment, restored_from, created_by)
VALUES (@item_id, @version, @name, @description, @definition, @comment, @restored_from, @created_by);

-- name: GetVersion :one
SELECT item_id, version, name, description, definition, comment, restored_from, created_by, created_at
FROM content_versions WHERE item_id = @item_id AND version = @version;

-- name: ListVersions :many
SELECT item_id, version, name, description, comment, restored_from, created_by, created_at
FROM content_versions WHERE item_id = @item_id ORDER BY version DESC;

-- name: CollectionChain :many
-- The collection and its ancestors, nearest first.
WITH RECURSIVE chain AS (
    SELECT c.id, c.parent_id, 0 AS depth FROM collections c WHERE c.id = @id
    UNION ALL
    SELECT p.id, p.parent_id, chain.depth + 1 FROM collections p JOIN chain ON p.id = chain.parent_id
)
SELECT id FROM chain ORDER BY depth;

-- name: CollectionDescendants :many
-- The collection and everything below it.
WITH RECURSIVE tree AS (
    SELECT c.id FROM collections c WHERE c.id = @id
    UNION
    SELECT c.id FROM collections c JOIN tree ON c.parent_id = tree.id
)
SELECT id FROM tree;

-- name: SearchContent :many
-- Collections and items matching a text query that the caller may view. The
-- permission filter is part of the statement: a collection is visible when
-- the user (or one of their groups) holds a grant on it or on an ancestor,
-- an item when its collection is visible or it has a grant of its own. The
-- containing collection is returned only when the caller can see it too
-- (the nil UUID and an empty name mean none).
-- @see_all is set for subjects that see everything (admins).
WITH RECURSIVE principals AS (
    SELECT 'user'::text AS ptype, @user_id::uuid AS pid
    UNION ALL
    SELECT 'group'::text, gm.group_id FROM group_members gm WHERE gm.user_id = @user_id::uuid
), reach AS (
    SELECT g.resource_id AS id
    FROM resource_grants g
    JOIN principals p ON p.ptype = g.principal_type AND p.pid = g.principal_id
    WHERE g.resource_type = 'collection'
    UNION
    SELECT c.id FROM collections c JOIN reach r ON c.parent_id = r.id
), hits AS (
    SELECT 'collection'::text AS type, c.id, c.name, c.description,
           (CASE WHEN @see_all::boolean OR c.parent_id IN (SELECT id FROM reach) THEN c.parent_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid AS collection_id,
           (CASE WHEN @see_all::boolean OR c.parent_id IN (SELECT id FROM reach) THEN coalesce(pc.name, '') ELSE '' END)::text AS collection_name,
           c.updated_at,
           (CASE WHEN @tsquery::text = '' THEN 0::real ELSE
               ts_rank(to_tsvector('simple', c.name || ' ' || c.description), to_tsquery('simple', @tsquery::text)) * 2
               + word_similarity(@term::text, c.name) END) AS score
    FROM collections c
    LEFT JOIN collections pc ON pc.id = c.parent_id
    WHERE (@see_all::boolean OR c.id IN (SELECT id FROM reach))
      AND (cardinality(@types::text[]) = 0 OR 'collection' = ANY (@types::text[]))
      AND (@tsquery::text = ''
           OR to_tsvector('simple', c.name || ' ' || c.description) @@ to_tsquery('simple', @tsquery::text)
           OR word_similarity(@term::text, c.name) >= 0.4)
    UNION ALL
    SELECT i.kind, i.id, i.name, i.description,
           (CASE WHEN @see_all::boolean OR i.collection_id IN (SELECT id FROM reach) THEN i.collection_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid,
           (CASE WHEN @see_all::boolean OR i.collection_id IN (SELECT id FROM reach) THEN coalesce(pc.name, '') ELSE '' END)::text,
           i.updated_at,
           (CASE WHEN @tsquery::text = '' THEN 0::real ELSE
               ts_rank(i.search, to_tsquery('simple', @tsquery::text)) * 2 + word_similarity(@term::text, i.name) END)
    FROM content_items i
    LEFT JOIN collections pc ON pc.id = i.collection_id
    WHERE (@see_all::boolean
           OR i.collection_id IN (SELECT id FROM reach)
           OR EXISTS (
               SELECT 1 FROM resource_grants g
               JOIN principals p ON p.ptype = g.principal_type AND p.pid = g.principal_id
               WHERE g.resource_type = i.kind AND g.resource_id = i.id))
      AND (cardinality(@types::text[]) = 0 OR i.kind = ANY (@types::text[]))
      AND (@tsquery::text = ''
           OR i.search @@ to_tsquery('simple', @tsquery::text)
           OR word_similarity(@term::text, i.name) >= 0.4)
)
SELECT type, id, name, description, collection_id, collection_name, updated_at
FROM hits
ORDER BY score DESC, updated_at DESC, id
LIMIT @row_limit::int;

-- name: ListItemDefinitions :many
-- Items of the given kinds with their definitions, for lineage. Callers
-- filter by access afterwards.
SELECT id, kind, collection_id, name, definition, created_by, updated_at
FROM content_items
WHERE kind = ANY(@kinds::text[])
ORDER BY id;

-- name: GetOfflineSettings :one
SELECT dashboard_id, enabled, allow_restricted, updated_by, updated_at
FROM dashboard_offline_settings WHERE dashboard_id = @dashboard_id;

-- name: UpsertOfflineSettings :one
INSERT INTO dashboard_offline_settings (dashboard_id, enabled, allow_restricted, updated_by)
VALUES (@dashboard_id, @enabled, @allow_restricted, @actor)
ON CONFLICT (dashboard_id) DO UPDATE
SET enabled = EXCLUDED.enabled, allow_restricted = EXCLUDED.allow_restricted,
    updated_by = EXCLUDED.updated_by, updated_at = now()
RETURNING dashboard_id, enabled, allow_restricted, updated_by, updated_at;
