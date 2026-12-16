-- name: InsertDefinition :one
INSERT INTO extract_definitions (
    id, name, data_source_id, source_kind, source_schema, source_table, model_id, columns, filter,
    strategy, strategy_config, cron, timezone, window_start, window_end, max_staleness_seconds,
    max_rows, max_bytes, idle_retention_days, enabled, next_refresh_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
RETURNING *;

-- name: GetDefinition :one
SELECT * FROM extract_definitions WHERE id = $1;

-- name: GetDefinitionForUpdate :one
SELECT * FROM extract_definitions WHERE id = $1 FOR UPDATE;

-- name: ListDefinitions :many
SELECT * FROM extract_definitions
WHERE (sqlc.narg(data_source_id)::uuid IS NULL OR data_source_id = sqlc.narg(data_source_id)::uuid)
ORDER BY lower(name), id;

-- name: UpdateDefinition :one
UPDATE extract_definitions SET
    name = $2, source_kind = $3, source_schema = $4, source_table = $5, model_id = $6, columns = $7, filter = $8,
    strategy = $9, strategy_config = $10, cron = $11, timezone = $12, window_start = $13, window_end = $14,
    max_staleness_seconds = $15, max_rows = $16, max_bytes = $17, idle_retention_days = $18, enabled = $19,
    next_refresh_at = sqlc.narg(next_refresh_at)::timestamptz, version = version + 1, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteDefinition :execrows
DELETE FROM extract_definitions WHERE id = $1;

-- name: RequestRefresh :one
UPDATE extract_definitions
SET status = 'queued', refresh_requested_at = now(), updated_at = now()
WHERE id = $1 AND status NOT IN ('queued', 'refreshing')
RETURNING *;

-- name: SetEnabled :one
UPDATE extract_definitions
SET enabled = sqlc.arg(enabled), next_refresh_at = sqlc.narg(next_refresh_at)::timestamptz, version = version + 1, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: InsertDefinitionVersion :exec
INSERT INTO extract_definition_versions (extract_id, version, definition, changed_by)
VALUES ($1, $2, $3, $4);

-- name: ListDefinitionVersions :many
SELECT * FROM extract_definition_versions WHERE extract_id = $1 ORDER BY version DESC LIMIT 100;

-- name: ListGenerationSummaries :many
SELECT id, state, size_bytes, row_count, created_at, promoted_at, retired_at
FROM extract_generations
WHERE extract_id = $1 AND state <> 'destroyed'
ORDER BY created_at DESC
LIMIT 20;

-- name: ServingSummaries :many
SELECT extract_id, id AS generation_id, size_bytes, row_count, promoted_at
FROM extract_generations WHERE state = 'promoted';

-- name: StoredBytes :many
SELECT extract_id, COALESCE(sum(size_bytes), 0)::bigint AS total_bytes
FROM extract_generations WHERE state <> 'destroyed' GROUP BY extract_id;

-- name: UpsertMode :one
INSERT INTO extract_modes (scope_kind, scope_id, mode) VALUES ($1, $2, $3)
ON CONFLICT (scope_kind, scope_id) DO UPDATE SET mode = EXCLUDED.mode, updated_at = now()
RETURNING *;

-- name: GetMode :one
SELECT * FROM extract_modes WHERE scope_kind = $1 AND scope_id = $2;

-- name: ModelDataSource :one
SELECT data_source FROM semantic_models WHERE id = $1;

-- name: DataSourceIDByName :one
SELECT id FROM data_sources WHERE lower(name) = lower($1);

-- name: DataSourceExists :one
SELECT EXISTS (SELECT 1 FROM data_sources WHERE id = $1);
