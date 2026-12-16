-- name: GetAuthSetting :one
SELECT value FROM auth_settings WHERE key = $1;

-- name: SetAuthSetting :exec
INSERT INTO auth_settings (key, value, updated_by, updated_at) VALUES ($1, $2, $3, now())
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: GetUserTOTP :one
SELECT * FROM user_totp WHERE user_id = $1;

-- name: GetUserTOTPForUpdate :one
SELECT * FROM user_totp WHERE user_id = $1 FOR UPDATE;

-- name: UpsertPendingTOTP :exec
INSERT INTO user_totp (user_id, secret, confirmed_at, last_step, created_at) VALUES ($1, $2, NULL, 0, now())
ON CONFLICT (user_id) DO UPDATE SET secret = EXCLUDED.secret, confirmed_at = NULL, last_step = 0, created_at = now()
WHERE user_totp.confirmed_at IS NULL;

-- name: ConfirmTOTP :execrows
UPDATE user_totp SET confirmed_at = now(), last_step = $2 WHERE user_id = $1 AND confirmed_at IS NULL;

-- name: AdvanceTOTPStep :execrows
UPDATE user_totp SET last_step = $2 WHERE user_id = $1 AND confirmed_at IS NOT NULL AND last_step < $2;

-- name: DeleteUserTOTP :execrows
DELETE FROM user_totp WHERE user_id = $1;

-- name: CountUserMFAMethods :one
SELECT (SELECT count(*) FROM user_totp t WHERE t.user_id = @user_id AND t.confirmed_at IS NOT NULL)::int AS totp,
       (SELECT count(*) FROM user_passkeys k WHERE k.user_id = @user_id)::int AS passkeys;

-- name: ListUserPasskeys :many
SELECT * FROM user_passkeys WHERE user_id = $1 ORDER BY created_at;

-- name: GetPasskeyByCredentialID :one
SELECT * FROM user_passkeys WHERE credential_id = $1;

-- name: CreatePasskey :exec
INSERT INTO user_passkeys (id, user_id, credential_id, name, credential) VALUES ($1, $2, $3, $4, $5);

-- name: UpdatePasskeyCredential :exec
UPDATE user_passkeys SET credential = $2, last_used_at = now() WHERE id = $1;

-- name: RenamePasskey :execrows
UPDATE user_passkeys SET name = $3 WHERE id = $1 AND user_id = $2;

-- name: DeletePasskey :execrows
DELETE FROM user_passkeys WHERE id = $1 AND user_id = $2;

-- name: DeleteUserPasskeys :execrows
DELETE FROM user_passkeys WHERE user_id = $1;

-- name: DeleteUserRecoveryCodes :execrows
DELETE FROM user_recovery_codes WHERE user_id = $1;

-- name: CreateRecoveryCode :exec
INSERT INTO user_recovery_codes (id, user_id, code_hash) VALUES ($1, $2, $3);

-- name: UseRecoveryCode :execrows
UPDATE user_recovery_codes SET used_at = now() WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL;

-- name: CountUnusedRecoveryCodes :one
SELECT count(*)::int FROM user_recovery_codes WHERE user_id = $1 AND used_at IS NULL;

-- name: CreateChallenge :exec
INSERT INTO auth_challenges (id, token_hash, kind, user_id, session_data, expires_at) VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetChallengeForUpdate :one
SELECT * FROM auth_challenges WHERE token_hash = $1 AND kind = $2 AND expires_at > now() FOR UPDATE;

-- name: SetChallengeSessionData :exec
UPDATE auth_challenges SET session_data = $2 WHERE id = $1;

-- name: BumpChallengeAttempts :one
UPDATE auth_challenges SET attempts = attempts + 1 WHERE id = $1 RETURNING attempts;

-- name: DeleteChallenge :exec
DELETE FROM auth_challenges WHERE id = $1;

-- name: DeleteExpiredChallenges :execrows
DELETE FROM auth_challenges WHERE expires_at < now();

-- name: TouchSessionAuthenticated :exec
UPDATE sessions SET authenticated_at = now() WHERE id = $1;

-- name: DeleteUserChallenges :exec
DELETE FROM auth_challenges WHERE user_id = $1;

-- name: UpgradeSessionToMFA :exec
UPDATE sessions
SET auth_method = CASE WHEN auth_method = 'password' THEN 'mfa' ELSE auth_method END,
    mfa_verified = true, authenticated_at = now()
WHERE id = $1 AND auth_method IN ('password', 'oidc', 'saml');

-- name: HasAnyRecoveryCode :one
SELECT EXISTS (SELECT 1 FROM user_recovery_codes WHERE user_id = $1);

-- name: ListMFAUserIDs :many
SELECT user_id FROM user_totp WHERE confirmed_at IS NOT NULL
UNION
SELECT user_id FROM user_passkeys;
