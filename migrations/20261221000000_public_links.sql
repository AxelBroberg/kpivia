-- Public links show one dashboard to anyone who holds the link (ADR-0030).
-- Every link expires, can carry a password and can be revoked. Only a hash of
-- the link's secret is stored.

-- +goose Up
CREATE TABLE public_links (
    id            uuid        PRIMARY KEY,
    dashboard_id  uuid        NOT NULL REFERENCES content_items (id) ON DELETE CASCADE,
    -- First characters of the secret, to recognise the link in lists.
    prefix        text        NOT NULL,
    token_hash    bytea       NOT NULL UNIQUE,
    -- Argon2id hash of the optional password; NULL: no password.
    password_hash text,
    -- Signs the unlock tokens given out after a correct password; never leaves the server.
    unlock_key    bytea       NOT NULL,
    -- The person whose access the link shows the dashboard with. The link stops
    -- working if they lose access, are disabled or are deleted.
    created_by    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz,
    use_count     bigint      NOT NULL DEFAULT 0,
    last_used_at  timestamptz
);
CREATE INDEX public_links_dashboard_idx ON public_links (dashboard_id);

COMMENT ON TABLE public_links IS 'Public dashboard links (internal/sharing).';

-- +goose Down
DROP TABLE public_links;
