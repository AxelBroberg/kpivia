-- The SCIM bearer token expires. Existing tokens get a year from the
-- migration, so that nothing stops working at once.

-- +goose Up
ALTER TABLE scim_settings ADD COLUMN token_expires_at timestamptz;
ALTER TABLE scim_settings ADD COLUMN token_expiry_audited_at timestamptz;
UPDATE scim_settings SET token_expires_at = now() + interval '365 days' WHERE token_hash IS NOT NULL;

COMMENT ON COLUMN scim_settings.token_expires_at IS 'When the SCIM bearer token stops working; NULL while no token exists.';

-- +goose Down
ALTER TABLE scim_settings DROP COLUMN token_expiry_audited_at;
ALTER TABLE scim_settings DROP COLUMN token_expires_at;
