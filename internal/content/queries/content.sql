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
