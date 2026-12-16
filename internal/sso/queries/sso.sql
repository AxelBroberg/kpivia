-- name: ListProviders :many
SELECT * FROM oidc_providers ORDER BY lower(name);

-- name: ListEnabledProviders :many
SELECT id, name FROM oidc_providers WHERE enabled ORDER BY lower(name);

-- name: CountEnabledProviders :one
SELECT count(*) FROM oidc_providers WHERE enabled;

-- name: GetProvider :one
SELECT * FROM oidc_providers WHERE id = $1;

-- name: CreateProvider :one
INSERT INTO oidc_providers (
    id, name, issuer_url, client_id, client_secret, scopes, enabled, jit_provisioning, default_role,
    email_claim, name_claim, groups_claim, group_role_mappings, require_email_verified, created_by, trust_email, allow_privileged_linking
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
RETURNING *;

-- name: UpdateProvider :one
UPDATE oidc_providers SET
    name = $2, issuer_url = $3, client_id = $4, client_secret = $5, scopes = $6, enabled = $7,
    jit_provisioning = $8, default_role = $9, email_claim = $10, name_claim = $11, groups_claim = $12,
    group_role_mappings = $13, require_email_verified = $14, trust_email = $15,
    allow_privileged_linking = $16, updated_at = now()
WHERE id = $1
RETURNING *;

-- Provider ids of both kinds are registered here; deleting the registry row
-- deletes the provider with its identities, synchronised roles and pending logins.
-- name: RegisterProvider :exec
INSERT INTO sso_providers (id, kind) VALUES ($1, $2);

-- name: DeleteProvider :execrows
DELETE FROM sso_providers WHERE id = $1 AND kind = 'oidc';

-- name: RoleExists :one
SELECT EXISTS (SELECT 1 FROM roles WHERE key = $1);

-- name: CreateLoginState :exec
INSERT INTO sso_login_states (id, state_hash, provider_id, nonce, code_verifier, redirect_to, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- Single use: the row is gone as soon as it has been read.
-- name: ConsumeLoginState :one
DELETE FROM sso_login_states WHERE state_hash = $1 AND expires_at > now() RETURNING *;

-- name: DeleteExpiredLoginStates :execrows
DELETE FROM sso_login_states WHERE expires_at < now();

-- name: GetIdentity :one
SELECT * FROM sso_identities WHERE provider_id = $1 AND subject = $2;

-- name: CreateIdentity :exec
INSERT INTO sso_identities (id, provider_id, subject, user_id, last_login_at) VALUES ($1, $2, $3, $4, now());

-- name: TouchIdentity :exec
UPDATE sso_identities SET last_login_at = now() WHERE id = $1;

-- name: UserHasRole :one
SELECT EXISTS (
    SELECT 1 FROM role_assignments a JOIN roles r ON r.id = a.role_id
    WHERE a.principal_type = 'user' AND a.principal_id = $1 AND r.key = $2
);

-- name: ListSyncedRoles :many
SELECT role_key FROM sso_synced_roles WHERE user_id = $1 AND provider_id = $2 ORDER BY role_key;

-- name: AddSyncedRole :exec
INSERT INTO sso_synced_roles (user_id, provider_id, role_key) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: RemoveSyncedRole :exec
DELETE FROM sso_synced_roles WHERE user_id = $1 AND provider_id = $2 AND role_key = $3;

-- name: CountOtherSyncedRoleSources :one
SELECT count(*) FROM sso_synced_roles WHERE user_id = $1 AND role_key = $2 AND provider_id <> $3;

-- name: GetEnabledProviderByIssuer :one
SELECT * FROM oidc_providers WHERE enabled AND issuer_url = $1 ORDER BY created_at LIMIT 1;
