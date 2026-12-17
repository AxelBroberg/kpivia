-- Instance branding (white-labelling): product name, colours, font preset, a
-- logo and text added to emails. One row; absent means the Kpivia defaults.

-- +goose Up
CREATE TABLE branding (
    singleton           boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    product_name        text        NOT NULL DEFAULT '' CHECK (char_length(product_name) <= 60),
    -- #rrggbb, or empty for the default colour.
    primary_colour       text        NOT NULL DEFAULT '' CHECK (primary_colour ~ '^(#[0-9a-f]{6})?$'),
    primary_colour_dark  text        NOT NULL DEFAULT '' CHECK (primary_colour_dark ~ '^(#[0-9a-f]{6})?$'),
    -- A preset key, see internal/branding; empty is the default font.
    font                text        NOT NULL DEFAULT '' CHECK (font ~ '^[a-z]{0,20}$'),
    email_header        text        NOT NULL DEFAULT '' CHECK (char_length(email_header) <= 500),
    email_footer        text        NOT NULL DEFAULT '' CHECK (char_length(email_footer) <= 1000),
    logo                bytea       CHECK (logo IS NULL OR length(logo) <= 262144),
    logo_type           text        NOT NULL DEFAULT '' CHECK (logo_type IN ('', 'image/png', 'image/jpeg', 'image/webp', 'image/svg+xml')),
    -- Bumped on every change to the logo, for cache busting.
    logo_version        integer     NOT NULL DEFAULT 0,
    updated_by          uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_at          timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE branding IS 'Instance branding; see internal/branding. At most one row.';

-- +goose Down
DROP TABLE branding;
