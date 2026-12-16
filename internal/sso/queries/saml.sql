-- name: ListSAMLProviders :many
SELECT * FROM saml_providers ORDER BY lower(name);

-- name: ListEnabledSAMLProviders :many
SELECT id, name FROM saml_providers WHERE enabled ORDER BY lower(name);

-- name: CountEnabledSAMLProviders :one
SELECT count(*) FROM saml_providers WHERE enabled;

-- name: GetSAMLProvider :one
SELECT * FROM saml_providers WHERE id = $1;

-- name: CreateSAMLProvider :one
INSERT INTO saml_providers (
    id, name, idp_entity_id, sso_url, metadata_url, signing_certs, name_id_format, subject_attribute, email_attribute,
    name_attribute, groups_attribute, trust_email, trust_idp_mfa, enabled, jit_provisioning, default_role,
    group_role_mappings, created_by, allow_privileged_linking
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
RETURNING *;

-- name: UpdateSAMLProvider :one
UPDATE saml_providers SET
    name = $2, idp_entity_id = $3, sso_url = $4, metadata_url = $5, signing_certs = $6, name_id_format = $7,
    subject_attribute = $8, email_attribute = $9, name_attribute = $10, groups_attribute = $11, trust_email = $12,
    trust_idp_mfa = $13, enabled = $14, jit_provisioning = $15, default_role = $16, group_role_mappings = $17,
    allow_privileged_linking = $18, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteSAMLProvider :execrows
DELETE FROM sso_providers WHERE id = $1 AND kind = 'saml';

-- name: CreateSAMLLoginState :exec
INSERT INTO saml_login_states (id, state_hash, provider_id, request_id, redirect_to, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- Single use: the row is gone as soon as it has been read.
-- name: ConsumeSAMLLoginState :one
DELETE FROM saml_login_states WHERE state_hash = $1 AND expires_at > now() RETURNING *;

-- name: DeleteExpiredSAMLLoginStates :execrows
DELETE FROM saml_login_states WHERE expires_at < now();

-- Returns one row when the assertion was new, none when it was seen before.
-- name: MarkSAMLAssertionSeen :execrows
INSERT INTO saml_seen_assertions (provider_id, assertion_hash, expires_at) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: DeleteExpiredSAMLAssertions :execrows
DELETE FROM saml_seen_assertions WHERE expires_at < now();
