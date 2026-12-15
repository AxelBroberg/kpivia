-- name: CreateUserToken :exec
INSERT INTO user_tokens (id, user_id, purpose, token_hash, expires_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ConsumeUserToken :one
-- Marks a valid token used and returns it; no row if unknown, expired or used.
UPDATE user_tokens SET used_at = now()
WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()
RETURNING *;

-- name: PeekUserToken :one
SELECT sqlc.embed(user_tokens), sqlc.embed(users)
FROM user_tokens JOIN users ON users.id = user_tokens.user_id
WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now();

-- name: InvalidateUserTokens :exec
UPDATE user_tokens SET used_at = now() WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL;

-- name: DeleteStaleUserTokens :execrows
DELETE FROM user_tokens WHERE id IN (
    SELECT id FROM user_tokens WHERE expires_at < now() - interval '30 days' LIMIT 1000
);
