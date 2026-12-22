-- name: InsertChannel :one
INSERT INTO delivery_channels (id, name, kind, secrets, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetChannel :one
SELECT * FROM delivery_channels WHERE id = $1;

-- name: ListChannels :many
SELECT * FROM delivery_channels ORDER BY lower(name);

-- name: UpdateChannel :one
UPDATE delivery_channels
SET name = $2, secrets = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteChannel :execrows
DELETE FROM delivery_channels WHERE id = $1;

-- name: InsertSubscription :one
INSERT INTO report_subscriptions (id, owner_id, name, target_kind, target_id, cron, timezone, format, message, send_as_owner, enabled, next_run_at, rule)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: GetSubscription :one
SELECT * FROM report_subscriptions WHERE id = $1;

-- name: GetSubscriptionForUpdate :one
SELECT * FROM report_subscriptions WHERE id = $1 FOR UPDATE;

-- name: ListSubscriptions :many
SELECT * FROM report_subscriptions
WHERE (sqlc.narg(owner_id)::uuid IS NULL OR owner_id = sqlc.narg(owner_id)::uuid)
ORDER BY lower(name), id;

-- name: UpdateSubscription :one
UPDATE report_subscriptions
SET name = $2, cron = $3, timezone = $4, format = $5, message = $6, send_as_owner = $7, rule = sqlc.narg(rule),
    enabled = $8, next_run_at = sqlc.narg(next_run_at)::timestamptz, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteSubscription :execrows
DELETE FROM report_subscriptions WHERE id = $1;

-- name: ClaimDueSubscriptions :many
SELECT * FROM report_subscriptions
WHERE enabled AND next_run_at IS NOT NULL AND next_run_at <= sqlc.arg(now)::timestamptz
ORDER BY next_run_at
LIMIT sqlc.arg(max_rows)::int
FOR UPDATE SKIP LOCKED;

-- name: AdvanceSubscription :exec
UPDATE report_subscriptions SET next_run_at = sqlc.narg(next_run_at)::timestamptz, last_run_at = sqlc.arg(last_run_at)::timestamptz WHERE id = sqlc.arg(id);

-- name: DeleteRecipients :exec
DELETE FROM report_recipients WHERE subscription_id = $1;

-- name: InsertRecipient :exec
INSERT INTO report_recipients (id, subscription_id, kind, user_id, email, channel_id)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListRecipients :many
SELECT r.id, r.subscription_id, r.kind, r.user_id, r.email, r.channel_id,
       u.email AS user_email, u.display_name AS user_name, u.status AS user_status,
       c.name AS channel_name, c.kind AS channel_kind
FROM report_recipients r
LEFT JOIN users u ON u.id = r.user_id
LEFT JOIN delivery_channels c ON c.id = r.channel_id
WHERE r.subscription_id = $1
ORDER BY r.id;

-- name: InsertRun :one
INSERT INTO report_runs (id, subscription_id, scheduled_for, trigger)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetRun :one
SELECT * FROM report_runs WHERE id = $1;

-- name: StartRun :exec
UPDATE report_runs SET status = 'running', started_at = coalesce(started_at, now()) WHERE id = $1;

-- name: FinishRun :exec
UPDATE report_runs SET status = $2, finished_at = now() WHERE id = $1;

-- name: ListRuns :many
SELECT * FROM report_runs WHERE subscription_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2;

-- name: UpsertDelivery :exec
INSERT INTO report_deliveries (id, run_id, recipient_id, status, reason)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (run_id, recipient_id)
DO UPDATE SET status = excluded.status, reason = excluded.reason, attempts = report_deliveries.attempts + 1;

-- name: ListDeliveries :many
SELECT * FROM report_deliveries WHERE run_id = $1 ORDER BY created_at, id;

-- name: GetUserRef :one
SELECT id, email, display_name, status, format_region, language FROM users WHERE id = $1 AND kind = 'user';

-- name: GetUserRefByEmail :one
SELECT id, email, display_name, status, format_region, language FROM users WHERE email = lower($1) AND kind = 'user';
