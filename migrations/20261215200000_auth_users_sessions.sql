-- Local accounts, server-side sessions and single-use tokens (invites and
-- password resets). Owned by internal/auth (workstream A). Other modules
-- reference users(id); group and role tables belong to internal/authz.

-- +goose Up
CREATE TABLE users (
    id                  uuid        PRIMARY KEY,
    -- user: a person; service_account: a non-human identity that only uses API tokens.
    kind                text        NOT NULL DEFAULT 'user' CHECK (kind IN ('user', 'service_account')),
    -- Normalised by the application (trimmed, lower case).
    email               text        NOT NULL CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 254),
    display_name        text        NOT NULL CHECK (length(display_name) BETWEEN 1 AND 200),
    -- invited: created by an invite, no credentials yet; disabled: may not sign in.
    status              text        NOT NULL CHECK (status IN ('invited', 'active', 'disabled')),
    -- Argon2id in PHC string format; NULL for users without a local password (SSO only, invited).
    password_hash       text,
    password_changed_at timestamptz,
    failed_login_count  integer     NOT NULL DEFAULT 0,
    locked_until        timestamptz,
    last_login_at       timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (email);

COMMENT ON TABLE users IS 'People and service accounts that can authenticate to Kpivia.';

CREATE TABLE sessions (
    id               uuid        PRIMARY KEY,
    -- SHA-256 of the opaque session token held in the cookie; the token itself is never stored.
    token_hash       bytea       NOT NULL UNIQUE,
    user_id          uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- How the user proved their identity: password, oidc or passkey.
    auth_method      text        NOT NULL,
    -- Last time the user presented credentials (sign-in or re-authentication).
    authenticated_at timestamptz NOT NULL,
    last_seen_at     timestamptz NOT NULL,
    -- Absolute expiry; the idle timeout is applied to last_seen_at.
    expires_at       timestamptz NOT NULL,
    ip               inet,
    user_agent       text        CHECK (length(user_agent) <= 512),
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

COMMENT ON TABLE sessions IS 'Server-side browser sessions. Rows past expires_at are purged.';

CREATE TABLE user_tokens (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL CHECK (purpose IN ('invite', 'password_reset')),
    -- SHA-256 of the token sent to the user.
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_tokens_user_id_idx ON user_tokens (user_id);

COMMENT ON TABLE user_tokens IS 'Single-use invite and password reset tokens.';

-- +goose Down
DROP TABLE user_tokens;
DROP TABLE sessions;
DROP TABLE users;
