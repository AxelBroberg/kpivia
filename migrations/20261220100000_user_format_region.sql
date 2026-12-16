-- The region whose conventions format a person's numbers, currencies and
-- dates (for example sv-SE). Empty follows the interface language. It follows
-- the person across devices and applies to scheduled emails and exports.

-- +goose Up
ALTER TABLE users ADD COLUMN format_region text NOT NULL DEFAULT '' CHECK (format_region ~ '^([a-z]{2}-[A-Z]{2})?$');

COMMENT ON COLUMN users.format_region IS 'BCP 47 language-region tag (for example sv-SE) that formats numbers and dates; empty follows the interface language.';

-- +goose Down
ALTER TABLE users DROP COLUMN format_region;
