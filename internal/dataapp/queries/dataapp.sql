-- name: InsertRequest :one
INSERT INTO app_requests (id, app_id, table_id, row_id, state, submitted_by)
VALUES (@id, @app_id, @table_id, @row_id, 'pending', @submitted_by)
RETURNING *;

-- name: GetRequest :one
SELECT * FROM app_requests WHERE app_id = @app_id AND id = @id;

-- name: GetRequestForUpdate :one
SELECT * FROM app_requests WHERE app_id = @app_id AND id = @id FOR UPDATE;

-- name: ListRequests :many
SELECT * FROM app_requests
WHERE app_id = @app_id
  AND (sqlc.narg('state')::text IS NULL OR state = sqlc.narg('state')::text)
  AND (sqlc.narg('after_id')::uuid IS NULL OR id < sqlc.narg('after_id')::uuid)
ORDER BY id DESC
LIMIT @max_rows;

-- name: DecideRequest :one
UPDATE app_requests
SET state = @state, decided_by = @decided_by, decided_at = now(), version = version + 1, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: AssignRequest :one
UPDATE app_requests
SET assignee_id = @assignee_id, version = version + 1, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: TouchRequest :one
UPDATE app_requests SET version = version + 1, updated_at = now() WHERE id = @id RETURNING *;

-- name: InsertEvent :one
INSERT INTO app_request_events (request_id, action, actor_id, comment, assignee_id)
VALUES (@request_id, @action, @actor_id, @comment, @assignee_id)
RETURNING *;

-- name: ListEvents :many
SELECT * FROM app_request_events WHERE request_id = @request_id ORDER BY seq;

-- name: InsertOutbox :exec
INSERT INTO app_outbox (id, request_id, event_seq, webhook_id, url, event, payload)
VALUES (@id, @request_id, @event_seq, @webhook_id, @url, @event, @payload);

-- name: ClaimOutbox :many
SELECT * FROM app_outbox
WHERE state = 'pending' AND next_at <= now()
ORDER BY next_at
LIMIT @max_rows
FOR UPDATE SKIP LOCKED;

-- name: MarkOutboxSent :exec
UPDATE app_outbox SET state = 'sent', attempts = attempts + 1, done_at = now(), last_error = '' WHERE id = @id;

-- name: MarkOutboxRetry :exec
UPDATE app_outbox
SET attempts = attempts + 1, next_at = @next_at, last_error = @last_error
WHERE id = @id;

-- name: MarkOutboxFailed :exec
UPDATE app_outbox
SET state = 'failed', attempts = attempts + 1, done_at = now(), last_error = @last_error
WHERE id = @id;

-- name: PurgeOutbox :execrows
DELETE FROM app_outbox WHERE state <> 'pending' AND done_at < sqlc.arg(before)::timestamptz;
