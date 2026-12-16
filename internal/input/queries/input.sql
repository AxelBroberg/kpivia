-- name: InsertTable :one
INSERT INTO input_tables (id, slug, name, description, columns, read_scope, write_scope, retention_days, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetTable :one
SELECT * FROM input_tables WHERE id = $1;

-- name: GetTableForUpdate :one
SELECT * FROM input_tables WHERE id = $1 FOR UPDATE;

-- name: ListTables :many
SELECT * FROM input_tables ORDER BY lower(name), id;

-- name: UpdateTable :one
UPDATE input_tables
SET name = $2, description = $3, columns = $4, read_scope = $5, write_scope = $6, retention_days = $7,
    version = version + 1, updated_at = now(), change_seq = change_seq + 1
WHERE id = $1
RETURNING *;

-- name: DeleteTable :execrows
DELETE FROM input_tables WHERE id = $1;

-- name: CountRows :one
SELECT count(*) FROM input_rows WHERE table_id = $1;

-- name: InsertRow :one
INSERT INTO input_rows (id, table_id, data, owner_id, updated_by)
VALUES ($1, $2, $3, $4, $4)
RETURNING *;

-- name: GetRow :one
SELECT * FROM input_rows WHERE table_id = $1 AND id = $2;

-- name: GetRowForUpdate :one
SELECT * FROM input_rows WHERE table_id = $1 AND id = $2 FOR UPDATE;

-- name: ListRows :many
-- Rows after a cursor (row IDs are UUIDv7, so they sort by creation time).
-- With owner_id set, only that person's rows.
SELECT * FROM input_rows
WHERE table_id = sqlc.arg(table_id)
  AND (sqlc.narg(after_id)::uuid IS NULL OR id > sqlc.narg(after_id)::uuid)
  AND (sqlc.narg(owner_id)::uuid IS NULL OR owner_id = sqlc.narg(owner_id)::uuid)
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: UpdateRow :one
UPDATE input_rows
SET data = $3, version = version + 1, updated_at = now(), updated_by = $4
WHERE table_id = $1 AND id = $2
RETURNING *;

-- name: DeleteRow :exec
DELETE FROM input_rows WHERE table_id = $1 AND id = $2;

-- name: LockTable :exec
-- Serialises writes that must check uniqueness across rows.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(key)::text, 0));

-- name: ValueTaken :one
-- Whether another row of the table already holds this value (as text) in a column.
SELECT EXISTS (
    SELECT 1 FROM input_rows
    WHERE table_id = $1 AND id <> $2 AND data ->> sqlc.arg(col)::text = sqlc.arg(val)::text
);

-- name: InsertHistory :one
INSERT INTO input_row_history (table_id, row_id, version, op, actor_id, changed, before, after)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListHistory :many
-- Newest first. row_id and before_seq are optional.
SELECT * FROM input_row_history
WHERE table_id = sqlc.arg(table_id)
  AND (sqlc.narg(row_id)::uuid IS NULL OR row_id = sqlc.narg(row_id)::uuid)
  AND (sqlc.narg(before_seq)::bigint IS NULL OR seq < sqlc.narg(before_seq)::bigint)
ORDER BY seq DESC
LIMIT sqlc.arg(max_rows);

-- name: ErasePersonalRows :execrows
-- Removes personal columns from current rows owned by a person or listed.
UPDATE input_rows
SET data = data - sqlc.arg(columns)::text[], version = version + 1, updated_at = now(), updated_by = NULL
WHERE table_id = sqlc.arg(table_id)
  AND (owner_id = sqlc.narg(owner_id)::uuid OR id = ANY (sqlc.arg(row_ids)::uuid[]));

-- name: EraseOwnerLinks :exec
-- Detaches the person from rows they own in a table.
UPDATE input_rows SET owner_id = NULL
WHERE table_id = $1 AND owner_id = $2;

-- name: ErasePersonalHistory :execrows
-- Pseudonymises history: removes personal columns from before and after of
-- entries about the listed rows or made by the person, and detaches the person.
UPDATE input_row_history
SET before = before - sqlc.arg(columns)::text[],
    after = after - sqlc.arg(columns)::text[],
    actor_id = CASE WHEN actor_id = sqlc.narg(person_id)::uuid THEN NULL ELSE actor_id END,
    erased_at = now()
WHERE table_id = sqlc.arg(table_id)
  AND (row_id = ANY (sqlc.arg(row_ids)::uuid[]) OR actor_id = sqlc.narg(person_id)::uuid);

-- name: RowIDsOwnedBy :many
SELECT id FROM input_rows WHERE table_id = $1 AND owner_id = $2;

-- name: PurgeHistory :execrows
-- Deletes history older than each table's retention period.
DELETE FROM input_row_history h
USING input_tables t
WHERE h.table_id = t.id AND t.retention_days IS NOT NULL
  AND h.at < now() - make_interval(days => t.retention_days);

-- name: BumpChangeSeq :exec
UPDATE input_tables SET change_seq = change_seq + 1 WHERE id = $1;

-- name: SetPublication :one
UPDATE input_tables
SET publish_source_id = @source_id, publish_table = @table_name, publish_error = '', published_at = NULL, published_seq = 0,
    change_seq = change_seq + 1
WHERE id = @id
RETURNING *;

-- name: ClearPublication :one
UPDATE input_tables
SET publish_source_id = NULL, publish_table = NULL, publish_error = '', published_at = NULL, published_seq = 0
WHERE id = @id
RETURNING *;

-- name: ListStaleTables :many
SELECT * FROM input_tables
WHERE publish_source_id IS NOT NULL AND change_seq > published_seq
ORDER BY change_seq
LIMIT @max_rows;

-- name: MarkPublished :exec
UPDATE input_tables SET published_seq = @seq, published_at = now(), publish_error = '' WHERE id = @id;

-- name: MarkPublishFailed :exec
UPDATE input_tables SET publish_error = @error WHERE id = @id;
