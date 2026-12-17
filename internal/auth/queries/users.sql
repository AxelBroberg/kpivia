-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: CreateUser :one
INSERT INTO users (id, kind, email, display_name, status, password_hash, password_changed_at)
VALUES ($1, $2, $3, $4, $5, $6, CASE WHEN $6::text IS NULL THEN NULL ELSE now() END)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: ListUsers :many
SELECT * FROM users WHERE kind = 'user' ORDER BY lower(display_name), email;

-- name: UpdateUserProfile :one
UPDATE users SET display_name = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetUserFormatRegion :one
UPDATE users SET format_region = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetUserStatus :one
-- disabled_by is 'admin' or 'scim' when disabling and NULL otherwise.
UPDATE users SET status = $2, disabled_by = sqlc.narg('disabled_by')::text, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetPassword :exec
UPDATE users
SET password_hash = $2, password_changed_at = now(), failed_login_count = 0, locked_until = NULL, updated_at = now()
WHERE id = $1;

-- name: ActivateInvitedUser :execrows
UPDATE users
SET status = 'active', display_name = $2, password_hash = $3, password_changed_at = now(), updated_at = now()
WHERE id = $1 AND status = 'invited';

-- name: RecordLoginFailure :one
UPDATE users
SET failed_login_count = failed_login_count + 1,
    locked_until = CASE WHEN failed_login_count + 1 >= sqlc.arg('threshold')::int
                        THEN now() + make_interval(secs => least(sqlc.arg('base_lock_seconds')::float8 * power(2, failed_login_count + 1 - sqlc.arg('threshold')::int), sqlc.arg('max_lock_seconds')::float8))
                        ELSE locked_until END
WHERE id = $1
RETURNING failed_login_count, locked_until;

-- name: RecordLoginSuccess :exec
UPDATE users SET failed_login_count = 0, locked_until = NULL, last_login_at = now() WHERE id = $1;

-- name: SearchUsers :many
-- Active people whose display name (or, when match_email, email) contains the
-- pattern. The pattern is already escaped for LIKE by the caller.
SELECT id, display_name, email FROM users
WHERE kind = 'user' AND status = 'active'
  AND (display_name ILIKE '%' || @pattern::text || '%' ESCAPE '\'
       OR (@match_email::bool AND email ILIKE '%' || @pattern::text || '%' ESCAPE '\'))
ORDER BY lower(display_name), id
LIMIT @max_rows::int;

-- name: UpdateUserEmail :one
UPDATE users SET email = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetUserLanguage :one
UPDATE users SET language = $2, updated_at = now() WHERE id = $1 RETURNING *;
