-- Metric follows and digests (issue #153, ADR-0017). A follow says "send me
-- this semantic metric at this cadence"; each run builds the digest once per
-- recipient, as that recipient, so a digest never exceeds the recipient's own
-- data access (internal/schedule, internal/insight).

-- +goose Up
CREATE TABLE metric_follows (
    id             uuid        PRIMARY KEY,
    owner_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    -- Semantic fields as model.name, validated against the model by the application.
    measure        text        NOT NULL CHECK (char_length(measure) BETWEEN 3 AND 300),
    time_dimension text        NOT NULL CHECK (char_length(time_dimension) BETWEEN 3 AND 300),
    -- Optional semantic filters, segments and dimensions to look for drivers in.
    filters        jsonb       NOT NULL DEFAULT '[]',
    segments       jsonb       NOT NULL DEFAULT '[]',
    dimensions     jsonb       NOT NULL DEFAULT '[]',
    frequency      text        NOT NULL CHECK (frequency IN ('daily', 'weekly', 'monthly')),
    -- Local hour of the day a digest is sent in timezone.
    hour           smallint    NOT NULL DEFAULT 7 CHECK (hour BETWEEN 0 AND 23),
    timezone       text        NOT NULL CHECK (char_length(timezone) BETWEEN 1 AND 64),
    -- Evaluate as the owner for recipients without an account. Off by
    -- default; same rules as report subscriptions.
    send_as_owner  boolean     NOT NULL DEFAULT false,
    enabled        boolean     NOT NULL DEFAULT true,
    next_run_at    timestamptz,
    last_run_at    timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX metric_follows_due_idx ON metric_follows (next_run_at) WHERE enabled;
CREATE INDEX metric_follows_owner_idx ON metric_follows (owner_id);

CREATE TABLE follow_recipients (
    id              uuid PRIMARY KEY,
    follow_id       uuid NOT NULL REFERENCES metric_follows (id) ON DELETE CASCADE,
    kind            text NOT NULL CHECK (kind IN ('user', 'email', 'channel')),
    user_id         uuid REFERENCES users (id) ON DELETE CASCADE,
    email           text CHECK (email IS NULL OR char_length(email) <= 254),
    channel_id      uuid REFERENCES delivery_channels (id) ON DELETE CASCADE,
    -- The recipient's own choices, made through the link in every message:
    -- unsubscribed, or a frequency no more frequent than the follow's.
    frequency       text CHECK (frequency IS NULL OR frequency IN ('daily', 'weekly', 'monthly')),
    unsubscribed_at timestamptz,
    -- Bearer token of the preference link, encrypted (internal/crypto).
    -- It can only unsubscribe or lower the frequency, never read data.
    token           bytea NOT NULL,
    CHECK ((kind = 'user' AND user_id IS NOT NULL AND email IS NULL AND channel_id IS NULL)
        OR (kind = 'email' AND email IS NOT NULL AND user_id IS NULL AND channel_id IS NULL)
        OR (kind = 'channel' AND channel_id IS NOT NULL AND user_id IS NULL AND email IS NULL))
);
CREATE INDEX follow_recipients_follow_idx ON follow_recipients (follow_id);

-- One row per recipient and scheduled run; it makes retries idempotent.
-- Reasons are short codes, never data.
CREATE TABLE follow_deliveries (
    follow_id     uuid        NOT NULL REFERENCES metric_follows (id) ON DELETE CASCADE,
    recipient_id  uuid        NOT NULL,
    scheduled_for timestamptz NOT NULL,
    status        text        NOT NULL CHECK (status IN ('sent', 'skipped', 'failed')),
    reason        text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (follow_id, recipient_id, scheduled_for)
);

-- +goose Down
DROP TABLE follow_deliveries;
DROP TABLE follow_recipients;
DROP TABLE metric_follows;
