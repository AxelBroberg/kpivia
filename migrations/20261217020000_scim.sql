-- SCIM 2.0 provisioning: instance settings and the bearer token (hashed), the
-- link between SCIM resources and users, and a source column on groups.
-- Owned by internal/scim. See docs/adr/0017-scim-provisioning.md.

-- +goose Up
-- Groups created through SCIM are the only ones SCIM may change; groups made
-- by administrators stay 'local'. external_id is the identity provider's id.
ALTER TABLE groups ADD COLUMN source text NOT NULL DEFAULT 'local' CHECK (source IN ('local', 'scim'));
ALTER TABLE groups ADD COLUMN external_id text CHECK (length(external_id) <= 512);
CREATE UNIQUE INDEX groups_scim_external_id_key ON groups (external_id) WHERE source = 'scim' AND external_id IS NOT NULL;

COMMENT ON COLUMN groups.source IS 'local: created in Kpivia; scim: created and managed by the identity provider (internal/scim).';

-- A single row. SCIM is off until an administrator enables it.
CREATE TABLE scim_settings (
    singleton          boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled            boolean     NOT NULL DEFAULT false,
    -- Whether SCIM may put people into groups that hold privileged roles.
    allow_admin_groups boolean     NOT NULL DEFAULT false,
    -- The OIDC provider whose users SCIM provisions: a sign-in through it may
    -- link to a SCIM user whose email the provider does not mark verified
    -- (Microsoft Entra ID never does).
    provider_id        uuid        REFERENCES oidc_providers (id) ON DELETE SET NULL,
    -- SHA-256 of the bearer token; NULL while none exists or after revocation.
    token_id           uuid,
    token_hash         bytea       UNIQUE,
    token_prefix       text,
    token_created_at   timestamptz,
    token_created_by   uuid        REFERENCES users (id) ON DELETE SET NULL,
    token_last_used_at timestamptz,
    token_last_audited_at timestamptz,
    updated_at         timestamptz NOT NULL DEFAULT now()
);
INSERT INTO scim_settings (singleton) VALUES (true);

COMMENT ON TABLE scim_settings IS 'SCIM 2.0 provisioning settings and bearer token hash (internal/scim).';

-- Users that the identity provider manages. Rows are created when SCIM
-- creates a user or first touches an existing one.
CREATE TABLE scim_users (
    user_id     uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    external_id text        CHECK (length(external_id) <= 512),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX scim_users_external_id_key ON scim_users (external_id) WHERE external_id IS NOT NULL;

COMMENT ON TABLE scim_users IS 'Users managed through SCIM and the identity provider''s externalId (internal/scim).';

-- +goose Down
DROP TABLE scim_users;
DROP TABLE scim_settings;
DROP INDEX groups_scim_external_id_key;
ALTER TABLE groups DROP COLUMN external_id;
ALTER TABLE groups DROP COLUMN source;
