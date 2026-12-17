-- The interface language a person chose (for example sv or nl-BE). Empty means
-- they have not chosen one: the browser's language or the instance default
-- applies. It follows the person across devices and selects the language of
-- emails and exports sent to them.

-- +goose Up
ALTER TABLE users ADD COLUMN language text NOT NULL DEFAULT '' CHECK (language ~ '^([a-z]{2}(-[A-Z]{2})?)?$');

COMMENT ON COLUMN users.language IS 'Interface language (a supported BCP 47 tag such as sv or nl-BE); empty means not chosen.';

-- +goose Down
ALTER TABLE users DROP COLUMN language;
