-- name: GetSettings :one
SELECT * FROM scim_settings;

-- name: UpdateSettings :one
UPDATE scim_settings
SET enabled = $1, allow_admin_groups = $2, provider_id = $3, updated_at = now()
RETURNING *;

-- name: SetToken :one
UPDATE scim_settings
SET token_id = $1, token_hash = $2, token_prefix = $3, token_created_at = now(), token_created_by = $4,
    token_expires_at = now() + make_interval(days => @days::int),
    token_last_used_at = NULL, token_last_audited_at = NULL, token_expiry_audited_at = NULL, updated_at = now()
RETURNING *;

-- name: ClearToken :execrows
UPDATE scim_settings
SET token_id = NULL, token_hash = NULL, token_prefix = NULL, token_created_at = NULL, token_created_by = NULL,
    token_expires_at = NULL, token_last_used_at = NULL, token_last_audited_at = NULL, token_expiry_audited_at = NULL, updated_at = now()
WHERE token_hash IS NOT NULL;

-- name: TouchToken :exec
UPDATE scim_settings SET token_last_used_at = now() WHERE token_id = $1;

-- name: MarkTokenAudited :exec
UPDATE scim_settings SET token_last_audited_at = now() WHERE token_id = $1;

-- name: MarkTokenExpiryAudited :exec
UPDATE scim_settings SET token_expiry_audited_at = now() WHERE token_id = $1;

-- name: ProviderExists :one
SELECT EXISTS (SELECT 1 FROM oidc_providers WHERE id = $1);

-- name: GetUser :one
SELECT u.id, u.email, u.display_name, u.status, u.created_at,
       GREATEST(u.updated_at, COALESCE(s.updated_at, u.updated_at))::timestamptz AS updated_at,
       s.external_id, (s.user_id IS NOT NULL)::bool AS managed
FROM users u LEFT JOIN scim_users s ON s.user_id = u.id
WHERE u.id = $1 AND u.kind = 'user';

-- name: FindUsers :many
-- People, optionally narrowed by (normalised) email or external id. total is
-- the number of matches before paging.
SELECT u.id, u.email, u.display_name, u.status, u.created_at,
       GREATEST(u.updated_at, COALESCE(s.updated_at, u.updated_at))::timestamptz AS updated_at,
       s.external_id, (s.user_id IS NOT NULL)::bool AS managed,
       count(*) OVER ()::bigint AS total
FROM users u LEFT JOIN scim_users s ON s.user_id = u.id
WHERE u.kind = 'user'
  AND (sqlc.narg('email')::text IS NULL OR u.email = sqlc.narg('email'))
  AND (sqlc.narg('external_id')::text IS NULL OR s.external_id = sqlc.narg('external_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR u.id = sqlc.narg('id'))
ORDER BY u.created_at, u.id
OFFSET @skip::int LIMIT @max_rows::int;

-- name: CountUsers :one
SELECT count(*)::bigint
FROM users u LEFT JOIN scim_users s ON s.user_id = u.id
WHERE u.kind = 'user'
  AND (sqlc.narg('email')::text IS NULL OR u.email = sqlc.narg('email'))
  AND (sqlc.narg('external_id')::text IS NULL OR s.external_id = sqlc.narg('external_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR u.id = sqlc.narg('id'));

-- name: EnsureScimUser :exec
INSERT INTO scim_users (user_id) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: SetUserExternalID :exec
UPDATE scim_users SET external_id = $2, updated_at = now() WHERE user_id = $1;

-- name: IsScimUser :one
SELECT EXISTS (SELECT 1 FROM scim_users WHERE user_id = $1);

-- name: ListMemberships :many
-- Groups (created through SCIM) of each of the given users.
SELECT m.user_id, g.id AS group_id, g.name
FROM group_members m JOIN groups g ON g.id = m.group_id
WHERE m.user_id = ANY (@user_ids::uuid[]) AND g.source = 'scim'
ORDER BY lower(g.name), g.id;

-- name: GetGroup :one
SELECT id, name, source, external_id, created_at, updated_at FROM groups WHERE id = $1 AND source = 'scim';

-- name: FindGroups :many
SELECT id, name, source, external_id, created_at, updated_at, count(*) OVER ()::bigint AS total
FROM groups
WHERE source = 'scim'
  AND (sqlc.narg('name')::text IS NULL OR lower(name) = lower(sqlc.narg('name')))
  AND (sqlc.narg('external_id')::text IS NULL OR external_id = sqlc.narg('external_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR id = sqlc.narg('id'))
ORDER BY created_at, id
OFFSET @skip::int LIMIT @max_rows::int;

-- name: CountGroups :one
SELECT count(*)::bigint FROM groups
WHERE source = 'scim'
  AND (sqlc.narg('name')::text IS NULL OR lower(name) = lower(sqlc.narg('name')))
  AND (sqlc.narg('external_id')::text IS NULL OR external_id = sqlc.narg('external_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR id = sqlc.narg('id'));

-- name: ListGroupMembers :many
SELECT m.group_id, u.id AS user_id, u.display_name
FROM group_members m JOIN users u ON u.id = m.user_id
WHERE m.group_id = ANY (@group_ids::uuid[])
ORDER BY m.group_id, m.created_at, u.id;

-- name: CountPeople :one
-- How many of the given ids are people (not service accounts).
SELECT count(*)::bigint FROM users WHERE id = ANY (@ids::uuid[]) AND kind = 'user';
