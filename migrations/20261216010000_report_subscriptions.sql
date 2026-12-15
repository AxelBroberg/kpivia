-- Scheduled report subscriptions and delivery channels (issue #50). See
-- internal/schedule and internal/delivery.
--
-- A subscription belongs to a user and targets a content item (a saved
-- question now, dashboards later). Each run evaluates the target once per
-- recipient, as that recipient, so nobody receives data they could not open
-- themselves. Job arguments carry IDs only.

-- +goose Up
-- Slack, Teams and webhook destinations. The URL (it can contain a token) and
-- the signing secret are stored encrypted (internal/crypto), never returned.
CREATE TABLE delivery_channels (
    id         uuid        PRIMARY KEY,
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    kind       text        NOT NULL CHECK (kind IN ('slack', 'teams', 'webhook')),
    secrets    bytea       NOT NULL,
    created_by text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX delivery_channels_name_key ON delivery_channels (lower(name));

CREATE TABLE report_subscriptions (
    id            uuid        PRIMARY KEY,
    owner_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    -- The target is {kind, id}: only questions today; dashboards plug in.
    target_kind   text        NOT NULL CHECK (target_kind IN ('question')),
    target_id     uuid        NOT NULL REFERENCES content_items (id) ON DELETE CASCADE,
    -- Five-field cron expression evaluated in timezone (an IANA name).
    cron          text        NOT NULL CHECK (char_length(cron) BETWEEN 9 AND 100),
    timezone      text        NOT NULL CHECK (char_length(timezone) BETWEEN 1 AND 64),
    format        text        NOT NULL DEFAULT 'csv' CHECK (format IN ('none', 'csv', 'xlsx')),
    message       text        NOT NULL DEFAULT '' CHECK (char_length(message) <= 2000),
    -- Run the query as the owner for recipients without an account (external
    -- email addresses, channels). Off by default; only admins can turn it on.
    send_as_owner boolean     NOT NULL DEFAULT false,
    enabled       boolean     NOT NULL DEFAULT true,
    next_run_at   timestamptz,
    last_run_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX report_subscriptions_due_idx ON report_subscriptions (next_run_at) WHERE enabled;
CREATE INDEX report_subscriptions_owner_idx ON report_subscriptions (owner_id);
CREATE INDEX report_subscriptions_target_idx ON report_subscriptions (target_id);

CREATE TABLE report_recipients (
    id              uuid PRIMARY KEY,
    subscription_id uuid NOT NULL REFERENCES report_subscriptions (id) ON DELETE CASCADE,
    kind            text NOT NULL CHECK (kind IN ('user', 'email', 'channel')),
    user_id         uuid REFERENCES users (id) ON DELETE CASCADE,
    email           text CHECK (email IS NULL OR char_length(email) <= 254),
    channel_id      uuid REFERENCES delivery_channels (id) ON DELETE CASCADE,
    CHECK ((kind = 'user' AND user_id IS NOT NULL AND email IS NULL AND channel_id IS NULL)
        OR (kind = 'email' AND email IS NOT NULL AND user_id IS NULL AND channel_id IS NULL)
        OR (kind = 'channel' AND channel_id IS NOT NULL AND user_id IS NULL AND email IS NULL))
);
CREATE INDEX report_recipients_subscription_idx ON report_recipients (subscription_id);

CREATE TABLE report_runs (
    id            uuid        PRIMARY KEY,
    subscription_id uuid      NOT NULL REFERENCES report_subscriptions (id) ON DELETE CASCADE,
    scheduled_for timestamptz NOT NULL,
    trigger       text        NOT NULL CHECK (trigger IN ('schedule', 'manual')),
    status        text        NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'partial', 'failed')),
    started_at    timestamptz,
    finished_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX report_runs_subscription_idx ON report_runs (subscription_id, created_at DESC);

-- One row per recipient and run; it makes retries idempotent. Reasons are
-- short codes, never data.
CREATE TABLE report_deliveries (
    id           uuid        PRIMARY KEY,
    run_id       uuid        NOT NULL REFERENCES report_runs (id) ON DELETE CASCADE,
    recipient_id uuid        NOT NULL,
    status       text        NOT NULL CHECK (status IN ('sent', 'skipped', 'failed')),
    reason       text        NOT NULL DEFAULT '',
    attempts     integer     NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_id, recipient_id)
);

-- +goose Down
DROP TABLE report_deliveries;
DROP TABLE report_runs;
DROP TABLE report_recipients;
DROP TABLE report_subscriptions;
DROP TABLE delivery_channels;
