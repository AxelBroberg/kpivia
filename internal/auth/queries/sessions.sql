-- name: CreateSession :one
INSERT INTO sessions (id, token_hash, user_id, auth_method, authenticated_at, last_seen_at, expires_at, ip, user_agent, mfa_verified)
VALUES ($1, $2, $3, $4, now(), now(), $5, $6, $7, $8)
RETURNING *;

-- name: GetSessionByTokenHash :one
SELECT sqlc.embed(sessions), sqlc.embed(users)
FROM sessions JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = $1;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now() WHERE id = $1;

-- name: ListUserSessions :many
SELECT * FROM sessions WHERE user_id = $1 AND expires_at > now() ORDER BY last_seen_at DESC;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = $1;

-- name: DeleteUserSession :execrows
DELETE FROM sessions WHERE id = $1 AND user_id = $2;

-- name: DeleteUserSessions :execrows
DELETE FROM sessions WHERE user_id = $1;

-- name: DeleteOtherUserSessions :execrows
DELETE FROM sessions WHERE user_id = $1 AND id <> $2;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE id IN (
    SELECT id FROM sessions WHERE expires_at < now() OR last_seen_at < now() - make_interval(secs => sqlc.arg('idle_seconds')::float8) LIMIT 1000
);
