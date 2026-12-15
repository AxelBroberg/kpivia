-- name: InsertRefreshJob :one
INSERT INTO refresh_jobs (id, owner_id, name, kind, target_kind, target_id, cron, timezone, enabled, warm_user_ids,
                          cache_ttl_minutes, dest_source_id, dest_table, retention_days, next_run_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, sqlc.narg(next_run_at)::timestamptz)
RETURNING *;

-- name: GetRefreshJob :one
SELECT * FROM refresh_jobs WHERE id = $1;

-- name: ListRefreshJobs :many
SELECT * FROM refresh_jobs ORDER BY lower(name), id;

-- name: UpdateRefreshJob :one
UPDATE refresh_jobs
SET name = $2, cron = $3, timezone = $4, enabled = $5, warm_user_ids = $6, cache_ttl_minutes = $7,
    dest_source_id = $8, dest_table = $9, retention_days = $10, next_run_at = sqlc.narg(next_run_at)::timestamptz, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteRefreshJob :execrows
DELETE FROM refresh_jobs WHERE id = $1;

-- name: ClaimDueRefreshJobs :many
SELECT * FROM refresh_jobs
WHERE enabled AND next_run_at IS NOT NULL AND next_run_at <= sqlc.arg(now)::timestamptz
ORDER BY next_run_at
LIMIT sqlc.arg(max_rows)::int
FOR UPDATE SKIP LOCKED;

-- name: AdvanceRefreshJob :exec
UPDATE refresh_jobs SET next_run_at = sqlc.narg(next_run_at)::timestamptz, last_run_at = sqlc.arg(last_run_at)::timestamptz WHERE id = sqlc.arg(id);

-- name: FinishRefreshJob :exec
UPDATE refresh_jobs SET last_status = $2, last_detail = $3, last_rows = sqlc.narg(last_rows)::bigint, last_run_at = $4 WHERE id = $1;
