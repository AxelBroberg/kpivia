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

-- name: ClaimDueExtracts :many
-- Enabled extracts whose schedule is due and that are not already queued or
-- running, plus manual requests (status queued without a job yet).
SELECT * FROM extract_definitions
WHERE enabled AND status IN ('idle', 'failed')
  AND next_refresh_at IS NOT NULL AND next_refresh_at <= sqlc.arg(now)::timestamptz
ORDER BY next_refresh_at
LIMIT sqlc.arg(max_rows)::int
FOR UPDATE SKIP LOCKED;

-- name: QueueExtract :exec
UPDATE extract_definitions SET status = 'queued', refresh_requested_at = sqlc.arg(now)::timestamptz, updated_at = now()
WHERE id = $1;

-- name: RescheduleExtract :exec
UPDATE extract_definitions SET next_refresh_at = sqlc.narg(next_refresh_at)::timestamptz, updated_at = now()
WHERE id = $1;

-- name: ListStaleQueued :many
-- Queued refreshes whose job seems lost (never started within the time).
SELECT * FROM extract_definitions
WHERE status = 'queued' AND refresh_requested_at < $1
ORDER BY refresh_requested_at
LIMIT 50
FOR UPDATE SKIP LOCKED;

-- name: StartRefresh :one
UPDATE extract_definitions
SET status = 'refreshing', refresh_started_at = sqlc.arg(now)::timestamptz, progress_rows = 0, cancel_requested = false, updated_at = now()
WHERE id = $1 AND status IN ('queued', 'idle', 'failed')
RETURNING *;

-- name: RequeueRefresh :exec
UPDATE extract_definitions SET status = 'queued', updated_at = now() WHERE id = $1 AND status = 'refreshing';

-- name: UpdateProgress :one
UPDATE extract_definitions SET progress_rows = $2, updated_at = now() WHERE id = $1 AND status = 'refreshing'
RETURNING cancel_requested;

-- name: RequestCancel :one
UPDATE extract_definitions SET cancel_requested = true, updated_at = now()
WHERE id = $1 AND status = 'refreshing'
RETURNING *;

-- name: FinishRefreshOK :one
UPDATE extract_definitions
SET status = 'idle', last_error = '', consecutive_failures = 0, last_refresh_at = sqlc.arg(now)::timestamptz,
    next_refresh_at = sqlc.narg(next_refresh_at)::timestamptz, cancel_requested = false, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: FinishRefreshFailed :one
UPDATE extract_definitions
SET status = 'failed', last_error = sqlc.arg(last_error), consecutive_failures = consecutive_failures + 1,
    next_refresh_at = sqlc.narg(next_refresh_at)::timestamptz, cancel_requested = false, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: FinishRefreshCancelled :exec
UPDATE extract_definitions
SET status = 'idle', last_error = 'The refresh was cancelled.', cancel_requested = false, updated_at = now()
WHERE id = $1;

-- name: RecoverStuckRefreshes :many
-- Refreshes whose worker died (no progress update for a long time).
UPDATE extract_definitions
SET status = 'failed', last_error = 'The refresh did not finish (the worker stopped); it will be retried.',
    consecutive_failures = consecutive_failures + 1, next_refresh_at = sqlc.arg(retry_at)::timestamptz, updated_at = now()
WHERE status = 'refreshing' AND updated_at < sqlc.arg(stale_before)::timestamptz
RETURNING id;

-- name: ListServable :many
-- Enabled extracts of a data source that have a promoted generation, with
-- the model they were built from (if any). Used by query routing.
SELECT d.id, d.source_kind, d.source_schema, d.source_table, d.model_id, d.columns, d.filter,
       d.max_staleness_seconds,
       g.id AS generation_id, g.created_at AS refreshed_at, g.stored_columns,
       (SELECT count(*) FROM extract_generations x
         WHERE x.extract_id = g.extract_id AND x.created_at <= g.created_at)::bigint AS generation_seq,
       m.name AS model_name
FROM extract_definitions d
JOIN extract_generations g ON g.extract_id = d.id AND g.state = 'promoted'
LEFT JOIN semantic_models m ON m.id = d.model_id
WHERE d.data_source_id = $1 AND d.enabled AND d.erase_requested_at IS NULL
ORDER BY d.created_at, d.id;

-- name: ListModeScopes :many
-- Modes that apply to a data source: its own and its models'.
SELECT e.scope_kind, e.scope_id, e.mode, COALESCE(m.name, '')::text AS model_name
FROM extract_modes e
LEFT JOIN semantic_models m ON e.scope_kind = 'model' AND m.id = e.scope_id
WHERE (e.scope_kind = 'data_source' AND e.scope_id = $1)
   OR (e.scope_kind = 'model' AND lower(m.data_source) = lower($2));

-- name: TouchUsed :exec
-- Records use for idle retention, at most once a minute per extract.
UPDATE extract_definitions SET last_used_at = now()
WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: RequestErase :many
-- Marks the extracts of a data source (or of one table) as holding data that
-- was erased at the source, and queues a refresh of each.
UPDATE extract_definitions SET
    erase_requested_at = sqlc.arg(now)::timestamptz,
    status = CASE WHEN status IN ('queued', 'refreshing') THEN status ELSE 'queued' END,
    refresh_requested_at = COALESCE(refresh_requested_at, sqlc.arg(now)::timestamptz),
    updated_at = now()
WHERE data_source_id = sqlc.arg(data_source_id)
  AND (sqlc.arg(source_table)::text = ''
       OR (source_kind = 'table' AND lower(source_table) = lower(sqlc.arg(source_table)::text)
           AND (sqlc.arg(source_schema)::text = '' OR lower(source_schema) = lower(sqlc.arg(source_schema)::text)))
       OR source_kind = 'model')
RETURNING id;

-- name: ClearEraseIfFresh :one
-- Clears the erasure marker when the refresh that just finished began after
-- it was set. Returns the extract id when cleared.
UPDATE extract_definitions SET erase_requested_at = NULL
WHERE id = $1 AND erase_requested_at IS NOT NULL AND erase_requested_at < sqlc.arg(began)::timestamptz
RETURNING id;

-- name: ErasePending :one
SELECT (erase_requested_at IS NOT NULL)::boolean AS pending FROM extract_definitions WHERE id = $1;

-- name: ListIdleServing :many
-- Extracts whose serving generation was not used for their idle retention.
SELECT d.id, d.idle_retention_days
FROM extract_definitions d
JOIN extract_generations g ON g.extract_id = d.id AND g.state = 'promoted'
WHERE d.idle_retention_days > 0
  AND COALESCE(d.last_used_at, g.created_at) < sqlc.arg(now)::timestamptz - make_interval(days => d.idle_retention_days);

-- name: ListExpiredServing :many
-- Extracts whose serving generation is older than the absolute retention.
SELECT d.id FROM extract_definitions d
JOIN extract_generations g ON g.extract_id = d.id AND g.state = 'promoted'
WHERE g.created_at < sqlc.arg(cutoff)::timestamptz;

-- name: DisableDefinition :exec
UPDATE extract_definitions SET enabled = false, next_refresh_at = NULL, status = 'idle',
    last_error = sqlc.arg(last_error)::text, version = version + 1, updated_at = now()
WHERE id = $1;
