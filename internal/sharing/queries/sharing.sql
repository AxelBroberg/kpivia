-- name: CreatePublicLink :one
INSERT INTO public_links (id, dashboard_id, prefix, token_hash, password_hash, unlock_key, created_by, expires_at)
VALUES (@id, @dashboard_id, @prefix, @token_hash, @password_hash, @unlock_key, @created_by, @expires_at)
RETURNING *;

-- name: ListPublicLinks :many
SELECT * FROM public_links WHERE dashboard_id = @dashboard_id ORDER BY created_at DESC, id;

-- name: GetPublicLinkByHash :one
SELECT * FROM public_links WHERE token_hash = @token_hash;

-- name: RevokePublicLink :one
UPDATE public_links SET revoked_at = now()
WHERE id = @id AND dashboard_id = @dashboard_id AND revoked_at IS NULL
RETURNING id;

-- name: TouchPublicLink :exec
UPDATE public_links SET use_count = use_count + 1, last_used_at = now() WHERE id = @id;
