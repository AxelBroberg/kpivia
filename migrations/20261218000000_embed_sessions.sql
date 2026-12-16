-- Embed sessions: short-lived, scope-limited bearer tokens that Microsoft 365
-- embeds (SharePoint, Teams) obtain by exchanging an Entra ID token. They are
-- API tokens of kind 'embed' so that authentication, revocation when a user is
-- disabled, throttled use audit and scopes work as for every token.
-- Owned by internal/auth. See docs/adr/0022-microsoft-365-embedding.md.

-- +goose Up
ALTER TABLE api_tokens ADD COLUMN kind text NOT NULL DEFAULT 'api' CHECK (kind IN ('api', 'embed'));

COMMENT ON COLUMN api_tokens.kind IS 'api: created by a person for scripts (listed in their account). embed: minted by the Microsoft 365 token exchange, lives at most minutes, never listed.';

-- +goose Down
ALTER TABLE api_tokens DROP COLUMN kind;
