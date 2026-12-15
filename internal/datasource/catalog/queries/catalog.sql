-- name: RequestSync :one
INSERT INTO catalog_syncs (data_source_id, status, requested_at)
VALUES (@data_source_id, 'queued', now())
ON CONFLICT (data_source_id) DO UPDATE SET
    status = CASE WHEN catalog_syncs.status = 'running' THEN 'running' ELSE 'queued' END,
    requested_at = now()
RETURNING *;

-- name: StartSync :exec
INSERT INTO catalog_syncs (data_source_id, status, started_at)
VALUES (@data_source_id, 'running', now())
ON CONFLICT (data_source_id) DO UPDATE SET status = 'running', started_at = now(), error = '';

-- name: FinishSync :exec
UPDATE catalog_syncs SET status = @status, error = @error, table_count = @table_count, finished_at = now()
WHERE data_source_id = @data_source_id;

-- name: GetSync :one
SELECT * FROM catalog_syncs WHERE data_source_id = @data_source_id;

-- name: UpsertTable :one
INSERT INTO catalog_tables (
    id, data_source_id, schema_name, table_name, kind, comment, row_estimate, primary_key, foreign_keys, synced_at
) VALUES (
    @id, @data_source_id, @schema_name, @table_name, @kind, @comment, @row_estimate, @primary_key, @foreign_keys, @synced_at
)
ON CONFLICT (data_source_id, schema_name, table_name) DO UPDATE SET
    kind = excluded.kind, comment = excluded.comment, row_estimate = excluded.row_estimate,
    primary_key = excluded.primary_key, foreign_keys = excluded.foreign_keys, synced_at = excluded.synced_at
RETURNING id;

-- name: DeleteStaleTables :execrows
DELETE FROM catalog_tables
WHERE data_source_id = @data_source_id AND NOT (id = ANY (@keep::uuid[]));

-- name: UpsertColumn :exec
INSERT INTO catalog_columns (
    id, table_id, name, position, database_type, type, nullable, comment, semantic_type, pii
) VALUES (
    @id, @table_id, @name, @position, @database_type, @type, @nullable, @comment, @semantic_type, @pii
)
ON CONFLICT (table_id, name) DO UPDATE SET
    position = excluded.position, database_type = excluded.database_type, type = excluded.type,
    nullable = excluded.nullable, comment = excluded.comment,
    semantic_type = excluded.semantic_type, pii = excluded.pii;

-- name: DeleteStaleColumns :exec
DELETE FROM catalog_columns WHERE table_id = @table_id AND NOT (name = ANY (@keep::text[]));

-- name: ListTables :many
SELECT * FROM catalog_tables WHERE data_source_id = @data_source_id ORDER BY schema_name, table_name;

-- name: ListColumns :many
SELECT c.* FROM catalog_columns c
JOIN catalog_tables t ON t.id = c.table_id
WHERE t.data_source_id = @data_source_id
ORDER BY c.table_id, c.position;

-- name: GetColumn :one
SELECT c.*, t.data_source_id FROM catalog_columns c
JOIN catalog_tables t ON t.id = c.table_id
WHERE c.id = @id;

-- name: SetColumnOverride :one
UPDATE catalog_columns SET semantic_type_override = @semantic_type_override, pii_override = @pii_override
WHERE id = @id
RETURNING *;

-- name: ListSourceIDs :many
SELECT id FROM data_sources ORDER BY id;
