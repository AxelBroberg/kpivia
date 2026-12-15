-- Multi-factor authentication: TOTP, passkeys (WebAuthn), recovery codes,
-- pending sign-ins and the instance's MFA policy. Owned by internal/auth.

-- +goose Up
CREATE TABLE auth_settings (
    key        text        PRIMARY KEY CHECK (key IN ('mfa.required')),
    value      text        NOT NULL,
    updated_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE auth_settings IS 'Instance-wide authentication settings (internal/auth). mfa.required: off, all or privileged.';

CREATE TABLE user_totp (
    user_id      uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- Shared secret, encrypted with internal/crypto (AAD "user_totp:<user_id>:secret").
    secret       bytea       NOT NULL,
    -- NULL while enrolment is pending (not yet confirmed with a valid code).
    confirmed_at timestamptz,
    -- Highest time step already accepted; a code is only accepted for a later step (replay protection).
    last_step    bigint      NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE user_totp IS 'TOTP credentials (RFC 6238), one per user.';

CREATE TABLE user_passkeys (
    id            uuid        PRIMARY KEY,
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    credential_id bytea       NOT NULL UNIQUE,
    name          text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    -- WebAuthn credential record (public key, sign counter, flags). Public data, not a secret.
    credential    jsonb       NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_used_at  timestamptz
);
CREATE INDEX user_passkeys_user_idx ON user_passkeys (user_id);

COMMENT ON TABLE user_passkeys IS 'Registered passkeys (WebAuthn credentials).';

CREATE TABLE user_recovery_codes (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- SHA-256 of the normalised code; the code is shown once at generation.
    code_hash  bytea       NOT NULL UNIQUE,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_recovery_codes_user_idx ON user_recovery_codes (user_id);

COMMENT ON TABLE user_recovery_codes IS 'Single-use MFA recovery codes, stored as SHA-256 hashes.';

CREATE TABLE auth_challenges (
    id           uuid        PRIMARY KEY,
    -- SHA-256 of the opaque token held by the client.
    token_hash   bytea       NOT NULL UNIQUE,
    -- mfa: password accepted, second factor pending; passkey_register and
    -- passkey_login: WebAuthn ceremonies in progress.
    kind         text        NOT NULL CHECK (kind IN ('mfa', 'passkey_register', 'passkey_login')),
    user_id      uuid        REFERENCES users (id) ON DELETE CASCADE,
    -- WebAuthn session data of the ceremony, if one is in progress.
    session_data jsonb,
    attempts     integer     NOT NULL DEFAULT 0,
    expires_at   timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auth_challenges_expires_idx ON auth_challenges (expires_at);

COMMENT ON TABLE auth_challenges IS 'Short-lived pending sign-ins and WebAuthn ceremonies. Rows past expires_at are purged.';

-- +goose Down
DROP TABLE auth_challenges;
DROP TABLE user_recovery_codes;
DROP TABLE user_passkeys;
DROP TABLE user_totp;
DROP TABLE auth_settings;
