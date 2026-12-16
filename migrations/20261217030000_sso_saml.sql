-- SAML 2.0 single sign-on (service provider side, SP-initiated Web Browser
-- SSO). SAML providers live in their own table; identities, synchronised
-- roles and the audit trail are shared with OpenID Connect through
-- sso_providers, a registry of every provider id. Owned by internal/sso.
-- See docs/adr/0018-saml-sso.md.

-- +goose Up
CREATE TABLE sso_providers (
    id   uuid PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('oidc', 'saml'))
);

COMMENT ON TABLE sso_providers IS 'Registry of single sign-on provider ids across oidc_providers and saml_providers, so that linked identities and synchronised roles can reference either kind. Deleting a row deletes the provider and everything that depends on it.';

INSERT INTO sso_providers (id, kind) SELECT id, 'oidc' FROM oidc_providers;

ALTER TABLE oidc_providers
    ADD CONSTRAINT oidc_providers_registry_fkey FOREIGN KEY (id) REFERENCES sso_providers (id) ON DELETE CASCADE;

ALTER TABLE sso_identities DROP CONSTRAINT sso_identities_provider_id_fkey;
ALTER TABLE sso_identities
    ADD CONSTRAINT sso_identities_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES sso_providers (id) ON DELETE CASCADE;

ALTER TABLE sso_synced_roles DROP CONSTRAINT sso_synced_roles_provider_id_fkey;
ALTER TABLE sso_synced_roles
    ADD CONSTRAINT sso_synced_roles_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES sso_providers (id) ON DELETE CASCADE;

COMMENT ON COLUMN sso_identities.subject IS 'The provider''s stable identifier of the person: the OIDC "sub" claim, or the SAML NameID (or the configured subject attribute).';

CREATE TABLE saml_providers (
    id                  uuid        PRIMARY KEY REFERENCES sso_providers (id) ON DELETE CASCADE,
    name                text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    -- Issuer the identity provider puts into responses and assertions.
    idp_entity_id       text        NOT NULL CHECK (length(idp_entity_id) BETWEEN 1 AND 1024),
    -- HTTP-Redirect single sign-on endpoint of the identity provider.
    sso_url             text        NOT NULL CHECK (length(sso_url) BETWEEN 8 AND 2048),
    -- Where the metadata came from, for the administrator's "refresh"; never fetched during a sign-in.
    metadata_url        text        CHECK (metadata_url IS NULL OR length(metadata_url) BETWEEN 8 AND 2048),
    -- PEM certificates whose keys may sign assertions (several during a key rotation). Public data.
    signing_certs       text[]      NOT NULL CHECK (cardinality(signing_certs) BETWEEN 1 AND 10),
    name_id_format      text        NOT NULL DEFAULT 'unspecified' CHECK (name_id_format IN ('unspecified', 'emailAddress', 'persistent')),
    -- Attribute names (Name or FriendlyName); empty uses the NameID or well-known names.
    subject_attribute   text        NOT NULL DEFAULT '',
    email_attribute     text        NOT NULL DEFAULT '',
    name_attribute      text        NOT NULL DEFAULT '',
    groups_attribute    text        NOT NULL DEFAULT '',
    -- The administrator vouches that the identity provider only issues verified email addresses.
    trust_email         boolean     NOT NULL DEFAULT false,
    -- Accept the authentication context of the assertion as proof of a second factor.
    trust_idp_mfa       boolean     NOT NULL DEFAULT false,
    enabled             boolean     NOT NULL DEFAULT true,
    jit_provisioning    boolean     NOT NULL DEFAULT false,
    default_role        text        REFERENCES roles (key) ON DELETE SET NULL ON UPDATE CASCADE,
    -- [{"group": "<value of the groups attribute>", "role": "<role key>"}]
    group_role_mappings jsonb       NOT NULL DEFAULT '[]',
    created_by          uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX saml_providers_name_idx ON saml_providers (lower(name));

COMMENT ON TABLE saml_providers IS 'SAML 2.0 identity providers configured by administrators (internal/sso). Holds no secrets: the certificates are public.';

CREATE TABLE saml_login_states (
    id          uuid        PRIMARY KEY,
    -- SHA-256 of the opaque RelayState (also held in the browser cookie).
    state_hash  bytea       NOT NULL UNIQUE,
    provider_id uuid        NOT NULL REFERENCES saml_providers (id) ON DELETE CASCADE,
    -- ID of the AuthnRequest we sent; the only InResponseTo the response may carry.
    request_id  text        NOT NULL,
    -- Same-origin path to return to after sign-in.
    redirect_to text        NOT NULL DEFAULT '/',
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX saml_login_states_expires_idx ON saml_login_states (expires_at);

COMMENT ON TABLE saml_login_states IS 'Pending SAML logins (RelayState hash and request ID). Single use; rows past expires_at are purged.';

CREATE TABLE saml_seen_assertions (
    provider_id    uuid        NOT NULL REFERENCES saml_providers (id) ON DELETE CASCADE,
    -- SHA-256 of the assertion ID.
    assertion_hash bytea       NOT NULL,
    expires_at     timestamptz NOT NULL,
    PRIMARY KEY (provider_id, assertion_hash)
);
CREATE INDEX saml_seen_assertions_expires_idx ON saml_seen_assertions (expires_at);

COMMENT ON TABLE saml_seen_assertions IS 'Hashes of accepted assertion IDs until the assertion expires, so that a captured assertion cannot be replayed. Rows past expires_at are purged.';

-- +goose Down
DROP TABLE saml_seen_assertions;
DROP TABLE saml_login_states;
DROP TABLE saml_providers;
DELETE FROM sso_identities WHERE provider_id NOT IN (SELECT id FROM oidc_providers);
DELETE FROM sso_synced_roles WHERE provider_id NOT IN (SELECT id FROM oidc_providers);
ALTER TABLE sso_synced_roles DROP CONSTRAINT sso_synced_roles_provider_id_fkey;
ALTER TABLE sso_synced_roles
    ADD CONSTRAINT sso_synced_roles_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES oidc_providers (id) ON DELETE CASCADE;
ALTER TABLE sso_identities DROP CONSTRAINT sso_identities_provider_id_fkey;
ALTER TABLE sso_identities
    ADD CONSTRAINT sso_identities_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES oidc_providers (id) ON DELETE CASCADE;
ALTER TABLE oidc_providers DROP CONSTRAINT oidc_providers_registry_fkey;
DROP TABLE sso_providers;
