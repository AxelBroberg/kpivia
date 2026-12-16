-- name: InsertFollow :one
INSERT INTO metric_follows (id, owner_id, name, measure, time_dimension, filters, segments, dimensions, frequency, hour, timezone, send_as_owner, enabled, next_run_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetFollow :one
SELECT * FROM metric_follows WHERE id = $1;

-- name: ListFollows :many
SELECT * FROM metric_follows
WHERE (sqlc.narg(owner_id)::uuid IS NULL OR owner_id = sqlc.narg(owner_id)::uuid)
ORDER BY lower(name), id;

-- name: UpdateFollow :one
UPDATE metric_follows
SET name = $2, measure = $3, time_dimension = $4, filters = $5, segments = $6, dimensions = $7,
    frequency = $8, hour = $9, timezone = $10, send_as_owner = $11, enabled = $12,
    next_run_at = sqlc.narg(next_run_at)::timestamptz, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteFollow :execrows
DELETE FROM metric_follows WHERE id = $1;

-- name: ClaimDueFollows :many
SELECT * FROM metric_follows
WHERE enabled AND next_run_at IS NOT NULL AND next_run_at <= sqlc.arg(now)::timestamptz
ORDER BY next_run_at
LIMIT sqlc.arg(max_rows)::int
FOR UPDATE SKIP LOCKED;

-- name: AdvanceFollow :exec
UPDATE metric_follows SET next_run_at = sqlc.narg(next_run_at)::timestamptz, last_run_at = sqlc.arg(last_run_at)::timestamptz WHERE id = sqlc.arg(id);

-- name: InsertFollowRecipient :exec
INSERT INTO follow_recipients (id, follow_id, kind, user_id, email, channel_id, token)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: DeleteFollowRecipient :exec
DELETE FROM follow_recipients WHERE id = $1 AND follow_id = $2;

-- name: ListFollowRecipients :many
SELECT r.id, r.follow_id, r.kind, r.user_id, r.email, r.channel_id, r.frequency, r.unsubscribed_at, r.token,
       u.display_name AS user_name, c.name AS channel_name
FROM follow_recipients r
LEFT JOIN users u ON u.id = r.user_id
LEFT JOIN delivery_channels c ON c.id = r.channel_id
WHERE r.follow_id = $1
ORDER BY r.id;

-- name: GetFollowRecipient :one
SELECT * FROM follow_recipients WHERE id = $1;

-- name: SetFollowRecipientPreferences :exec
UPDATE follow_recipients
SET frequency = sqlc.narg(frequency)::text, unsubscribed_at = sqlc.narg(unsubscribed_at)::timestamptz
WHERE id = sqlc.arg(id);

-- name: ListFollowDeliveries :many
SELECT recipient_id, status FROM follow_deliveries WHERE follow_id = $1 AND scheduled_for = $2;

-- name: UpsertFollowDelivery :exec
INSERT INTO follow_deliveries (follow_id, recipient_id, scheduled_for, status, reason)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (follow_id, recipient_id, scheduled_for)
DO UPDATE SET status = EXCLUDED.status, reason = EXCLUDED.reason;
