-- API tokens for users and service accounts. Owned by internal/auth.
-- Only the SHA-256 of a token is stored; the token is shown once on creation.

-- +goose Up
CREATE TABLE api_tokens (
    id           uuid        PRIMARY KEY,
    -- The user or service account the token acts as. Deleting it deletes its tokens.
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    -- First characters of the token (for example "kpv_Ab3dE"), to recognise it in lists and logs.
    prefix       text        NOT NULL,
    token_hash   bytea       NOT NULL UNIQUE,
    -- Permissions the token is limited to; NULL: all permissions of its owner.
    scopes       text[],
    expires_at   timestamptz NOT NULL,
    created_by   uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    last_used_ip inet,
    revoked_at   timestamptz
);
CREATE INDEX api_tokens_user_idx ON api_tokens (user_id);

COMMENT ON TABLE api_tokens IS 'Hashed API tokens of users and service accounts (internal/auth).';

-- +goose Down
DROP TABLE api_tokens;
