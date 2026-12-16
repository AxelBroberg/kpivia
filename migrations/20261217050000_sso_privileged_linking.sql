-- Linking a sign-in to an existing account by email address is a way to take
-- the account over if the provider's address claim cannot be trusted. Accounts
-- that hold privileged permissions are therefore never linked automatically
-- unless an administrator allows it per provider. OpenID Connect providers
-- also get trust_email, like SAML providers already have: honour a verified
-- address even when the email claim is not the standard "email" claim.
-- Owned by internal/sso. See docs/adr/0016-oidc-sso.md and 0020-saml-sso.md.

-- +goose Up
ALTER TABLE oidc_providers
    ADD COLUMN trust_email              boolean NOT NULL DEFAULT false,
    ADD COLUMN allow_privileged_linking boolean NOT NULL DEFAULT false;

ALTER TABLE saml_providers
    ADD COLUMN allow_privileged_linking boolean NOT NULL DEFAULT false;

COMMENT ON COLUMN oidc_providers.trust_email IS 'The provider only issues verified addresses in the configured email claim. Needed to trust email_verified or link by email when that claim is not "email".';
COMMENT ON COLUMN oidc_providers.allow_privileged_linking IS 'Allow linking a verified address to an existing account that holds privileged permissions. Off by default: such accounts need an explicit administrator action.';
COMMENT ON COLUMN saml_providers.allow_privileged_linking IS 'Allow linking a trusted address to an existing account that holds privileged permissions. Off by default.';

-- +goose Down
ALTER TABLE saml_providers DROP COLUMN allow_privileged_linking;
ALTER TABLE oidc_providers DROP COLUMN allow_privileged_linking, DROP COLUMN trust_email;
