-- License key management from the admin UI (issue #184), see
-- internal/licenseadmin.

-- +goose Up
-- The license key uploaded by an administrator, encrypted with
-- internal/crypto (listed in app.EncryptedFields). At most one row.
CREATE TABLE license_key (
    id          uuid        PRIMARY KEY,
    token       bytea       NOT NULL,
    -- Non-secret copy of the license id, to notice changes made by another replica.
    license_id  text        NOT NULL,
    updated_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE license_key IS 'License key uploaded in the admin UI, encrypted; see internal/licenseadmin.';

-- Expiry notices already audited, so that each stage is recorded once per license.
CREATE TABLE license_notices (
    license_id  text        NOT NULL,
    stage       text        NOT NULL,
    notified_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (license_id, stage)
);

-- +goose Down
DROP TABLE license_notices;
DROP TABLE license_key;
