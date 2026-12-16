-- OpenID Connect single sign-on: providers managed by administrators,
-- linked identities, roles granted by group mappings and pending logins.
-- Owned by internal/sso. See docs/adr/0013-oidc-sso.md.

-- +goose Up
ALTER TABLE auth_settings DROP CONSTRAINT auth_settings_key_check;
ALTER TABLE auth_settings ADD CONSTRAINT auth_settings_key_check
    CHECK (key IN ('mfa.required', 'sso.enforce', 'sso.break_glass_emails'));

COMMENT ON TABLE auth_settings IS 'Instance-wide authentication settings (internal/auth). mfa.required: off, all or privileged. sso.enforce: true or false. sso.break_glass_emails: JSON array of local administrator email addresses that may still use passwords while SSO is enforced.';

-- True when the session proved a second factor, either through the identity
-- provider (amr claim) or by a local factor after the OIDC redirect. Only
-- read for auth_method 'oidc'; password sessions use auth_method 'mfa'.
ALTER TABLE sessions ADD COLUMN mfa_verified boolean NOT NULL DEFAULT false;

CREATE TABLE oidc_providers (
    id                     uuid        PRIMARY KEY,
    name                   text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    issuer_url             text        NOT NULL CHECK (length(issuer_url) BETWEEN 8 AND 2048),
    client_id              text        NOT NULL CHECK (length(client_id) BETWEEN 1 AND 512),
    -- Encrypted with internal/crypto (AAD "oidc_providers:<id>:client_secret"); NULL for public clients (PKCE only).
    client_secret          bytea,
    scopes                 text[]      NOT NULL DEFAULT ARRAY['openid', 'email', 'profile'],
    enabled                boolean     NOT NULL DEFAULT true,
    jit_provisioning       boolean     NOT NULL DEFAULT false,
    default_role           text        REFERENCES roles (key) ON DELETE SET NULL ON UPDATE CASCADE,
    email_claim            text        NOT NULL DEFAULT 'email',
    name_claim             text        NOT NULL DEFAULT 'name',
    groups_claim           text        NOT NULL DEFAULT 'groups',
    -- [{"group": "<value of the groups claim>", "role": "<role key>"}]
    group_role_mappings    jsonb       NOT NULL DEFAULT '[]',
    require_email_verified boolean     NOT NULL DEFAULT true,
    created_by             uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX oidc_providers_name_idx ON oidc_providers (lower(name));

COMMENT ON TABLE oidc_providers IS 'OpenID Connect identity providers configured by administrators (internal/sso).';

CREATE TABLE sso_identities (
    id            uuid        PRIMARY KEY,
    provider_id   uuid        NOT NULL REFERENCES oidc_providers (id) ON DELETE CASCADE,
    -- The "sub" claim: the provider's stable identifier of the person.
    subject       text        NOT NULL CHECK (length(subject) BETWEEN 1 AND 255),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_login_at timestamptz,
    UNIQUE (provider_id, subject)
);
CREATE INDEX sso_identities_user_idx ON sso_identities (user_id);

COMMENT ON TABLE sso_identities IS 'Links a provider subject to a Kpivia user. Created only by matching a verified email or by JIT provisioning.';

CREATE TABLE sso_synced_roles (
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider_id uuid        NOT NULL REFERENCES oidc_providers (id) ON DELETE CASCADE,
    role_key    text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, provider_id, role_key)
);

COMMENT ON TABLE sso_synced_roles IS 'Roles that group mappings granted to a user. Only these are removed again when the mapping no longer applies; roles assigned by hand are never touched.';

CREATE TABLE sso_login_states (
    id            uuid        PRIMARY KEY,
    -- SHA-256 of the opaque state value (also held in the browser cookie).
    state_hash    bytea       NOT NULL UNIQUE,
    provider_id   uuid        NOT NULL REFERENCES oidc_providers (id) ON DELETE CASCADE,
    nonce         text        NOT NULL,
    -- PKCE verifier, encrypted with internal/crypto (AAD "sso_login_states:<id>:code_verifier").
    code_verifier bytea       NOT NULL,
    -- Same-origin path to return to after sign-in.
    redirect_to   text        NOT NULL DEFAULT '/',
    expires_at    timestamptz NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sso_login_states_expires_idx ON sso_login_states (expires_at);

COMMENT ON TABLE sso_login_states IS 'Pending OIDC logins (state, nonce, PKCE verifier). Single use; rows past expires_at are purged.';

-- +goose Down
DROP TABLE sso_login_states;
DROP TABLE sso_synced_roles;
DROP TABLE sso_identities;
DROP TABLE oidc_providers;
ALTER TABLE sessions DROP COLUMN mfa_verified;
DELETE FROM auth_settings WHERE key <> 'mfa.required';
ALTER TABLE auth_settings DROP CONSTRAINT auth_settings_key_check;
ALTER TABLE auth_settings ADD CONSTRAINT auth_settings_key_check CHECK (key IN ('mfa.required'));
