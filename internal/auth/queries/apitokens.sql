-- name: CreateAPIToken :one
INSERT INTO api_tokens (id, user_id, name, prefix, token_hash, scopes, expires_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: CreateEmbedToken :one
INSERT INTO api_tokens (id, user_id, name, prefix, token_hash, scopes, expires_at, kind)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'embed')
RETURNING *;

-- name: GetAPITokenByHash :one
SELECT sqlc.embed(api_tokens), sqlc.embed(users)
FROM api_tokens JOIN users ON users.id = api_tokens.user_id
WHERE api_tokens.token_hash = $1;

-- name: GetAPIToken :one
SELECT * FROM api_tokens WHERE id = $1;

-- name: ListAPITokens :many
SELECT * FROM api_tokens
WHERE user_id = $1 AND revoked_at IS NULL AND kind = 'api'
ORDER BY created_at DESC;

-- name: RevokeAPIToken :execrows
UPDATE api_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeUserAPITokens :execrows
UPDATE api_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = now(), last_used_ip = sqlc.narg('ip') WHERE id = $1;

-- name: PurgeAPITokens :execrows
DELETE FROM api_tokens
WHERE (revoked_at IS NOT NULL AND revoked_at < now() - interval '90 days')
   OR expires_at < now() - interval '90 days'
   OR (kind = 'embed' AND expires_at < now() - interval '1 day');

-- name: ListServiceAccounts :many
SELECT * FROM users WHERE kind = 'service_account' ORDER BY lower(display_name);

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1 AND kind = $2;
