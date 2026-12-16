-- name: LockExtractQuota :exec
-- Serialises quota checks and promotions across processes (transaction scoped).
SELECT pg_advisory_xact_lock(hashtext('kpivia.extracts'));

-- name: UsageTotal :one
SELECT COALESCE(sum(size_bytes), 0)::bigint AS total_bytes
FROM extract_generations WHERE state <> 'destroyed';

-- name: UsageByExtract :one
SELECT COALESCE(sum(size_bytes), 0)::bigint AS total_bytes
FROM extract_generations WHERE state <> 'destroyed' AND extract_id = $1;

-- name: InsertGeneration :one
INSERT INTO extract_generations (id, extract_id, state, file_name, encryption, wrapped_key, size_bytes, created_at)
VALUES ($1, $2, 'staging', $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetGeneration :one
SELECT * FROM extract_generations WHERE id = $1;

-- name: GetGenerationForUpdate :one
SELECT * FROM extract_generations WHERE id = $1 FOR UPDATE;

-- name: GetPromoted :one
SELECT * FROM extract_generations WHERE extract_id = $1 AND state = 'promoted';

-- name: ListGenerations :many
SELECT * FROM extract_generations WHERE extract_id = $1 AND state <> 'destroyed' ORDER BY created_at DESC;

-- name: RetirePromoted :many
UPDATE extract_generations
SET state = 'retired', retired_at = sqlc.arg(now)::timestamptz, destroy_after = sqlc.arg(destroy_after)::timestamptz
WHERE extract_id = $1 AND state = 'promoted'
RETURNING *;

-- name: PromoteGeneration :one
UPDATE extract_generations
SET state = 'promoted', promoted_at = sqlc.arg(now)::timestamptz, size_bytes = sqlc.arg(size_bytes), row_count = sqlc.arg(row_count),
    stored_columns = sqlc.arg(stored_columns)::text[], definition_hash = sqlc.arg(definition_hash)::text,
    full_refresh = sqlc.arg(full_refresh)::boolean
WHERE id = sqlc.arg(id) AND state = 'staging'
RETURNING *;

-- name: AbandonStaging :one
UPDATE extract_generations
SET state = 'retired', retired_at = sqlc.arg(now)::timestamptz, destroy_after = sqlc.arg(now)::timestamptz
WHERE id = $1 AND state = 'staging'
RETURNING *;

-- name: ListStaleStaging :many
SELECT * FROM extract_generations WHERE state = 'staging' AND created_at < $1;

-- name: ListDestroyable :many
SELECT * FROM extract_generations
WHERE state = 'retired' AND destroy_after <= $1
ORDER BY destroy_after
LIMIT $2;

-- name: DestroyKey :exec
UPDATE extract_generations SET wrapped_key = NULL WHERE id = $1;

-- name: MarkDestroyed :exec
UPDATE extract_generations
SET state = 'destroyed', wrapped_key = NULL, destroyed_at = $2
WHERE id = $1;

-- name: ListLiveFiles :many
SELECT id, file_name FROM extract_generations WHERE state <> 'destroyed';

-- name: RetireRetiredNow :many
-- Makes every retired generation of an extract destroyable right away.
UPDATE extract_generations SET destroy_after = sqlc.arg(now)::timestamptz
WHERE extract_id = $1 AND state = 'retired'
RETURNING *;

-- name: LastFullRefresh :one
SELECT created_at FROM extract_generations
WHERE extract_id = $1 AND full_refresh AND promoted_at IS NOT NULL
ORDER BY created_at DESC LIMIT 1;
