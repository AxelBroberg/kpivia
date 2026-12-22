-- name: InsertAlert :one
INSERT INTO alerts (id, owner_id, name, target_kind, target_id, condition, cron, timezone, repeat_minutes, notify_on_recovery, send_as_owner, enabled, next_run_at, rule, target_block)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, sqlc.narg(next_run_at)::timestamptz, sqlc.narg(rule), sqlc.narg(target_block))
RETURNING *;

-- name: GetAlert :one
SELECT * FROM alerts WHERE id = $1;

-- name: ListAlerts :many
SELECT * FROM alerts
WHERE (sqlc.narg(owner_id)::uuid IS NULL OR owner_id = sqlc.narg(owner_id)::uuid)
ORDER BY lower(name), id;

-- name: UpdateAlert :one
UPDATE alerts
SET name = $2, condition = $3, cron = $4, timezone = $5, repeat_minutes = $6, notify_on_recovery = $7,
    send_as_owner = $8, enabled = $9, rule = sqlc.narg(rule), next_run_at = sqlc.narg(next_run_at)::timestamptz, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SnoozeAlert :one
UPDATE alerts SET snoozed_until = sqlc.narg(snoozed_until)::timestamptz, updated_at = now() WHERE id = $1 RETURNING *;

-- name: DeleteAlert :execrows
DELETE FROM alerts WHERE id = $1;

-- name: ClaimDueAlerts :many
SELECT * FROM alerts
WHERE enabled AND next_run_at IS NOT NULL AND next_run_at <= sqlc.arg(now)::timestamptz
ORDER BY next_run_at
LIMIT sqlc.arg(max_rows)::int
FOR UPDATE SKIP LOCKED;

-- name: AdvanceAlert :exec
UPDATE alerts SET next_run_at = sqlc.narg(next_run_at)::timestamptz, last_run_at = sqlc.arg(last_run_at)::timestamptz WHERE id = sqlc.arg(id);

-- name: DeleteAlertRecipients :exec
DELETE FROM alert_recipients WHERE alert_id = $1;

-- name: InsertAlertRecipient :exec
INSERT INTO alert_recipients (id, alert_id, kind, user_id, email, channel_id)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListAlertRecipients :many
SELECT r.id, r.alert_id, r.kind, r.user_id, r.email, r.channel_id,
       u.display_name AS user_name, c.name AS channel_name
FROM alert_recipients r
LEFT JOIN users u ON u.id = r.user_id
LEFT JOIN delivery_channels c ON c.id = r.channel_id
WHERE r.alert_id = $1
ORDER BY r.id;

-- name: GetAlertState :one
SELECT * FROM alert_states WHERE alert_id = $1 AND recipient_id = $2;

-- name: UpsertAlertState :exec
INSERT INTO alert_states (alert_id, recipient_id, state, since, last_value, evaluated_at, notified_state, notified_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (alert_id, recipient_id) DO UPDATE
SET state = excluded.state, since = excluded.since, last_value = excluded.last_value, evaluated_at = excluded.evaluated_at,
    notified_state = excluded.notified_state, notified_at = excluded.notified_at;

-- name: InsertAlertEvent :exec
INSERT INTO alert_events (id, alert_id, recipient_id, from_state, to_state, notice)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListAlertEvents :many
SELECT * FROM alert_events WHERE alert_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2;
