-- Alerts (issue #51): a saved question is evaluated on a schedule and
-- recipients are notified when a condition holds. See internal/schedule.
--
-- The condition depends on data, so it is evaluated once per recipient, as
-- that recipient (like report subscriptions); state is kept per recipient.

-- +goose Up
CREATE TABLE alerts (
    id                 uuid        PRIMARY KEY,
    owner_id           uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name               text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    target_kind        text        NOT NULL CHECK (target_kind IN ('question')),
    target_id          uuid        NOT NULL REFERENCES content_items (id) ON DELETE CASCADE,
    -- {"kind":"threshold"|"change"|"missing", ...}, validated by the application.
    condition          jsonb       NOT NULL,
    cron               text        NOT NULL CHECK (char_length(cron) BETWEEN 9 AND 100),
    timezone           text        NOT NULL CHECK (char_length(timezone) BETWEEN 1 AND 64),
    -- Minutes between repeated notices while firing; 0 notifies once per change.
    repeat_minutes     integer     NOT NULL DEFAULT 0 CHECK (repeat_minutes BETWEEN 0 AND 10080),
    notify_on_recovery boolean     NOT NULL DEFAULT true,
    send_as_owner      boolean     NOT NULL DEFAULT false,
    enabled            boolean     NOT NULL DEFAULT true,
    snoozed_until      timestamptz,
    next_run_at        timestamptz,
    last_run_at        timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX alerts_due_idx ON alerts (next_run_at) WHERE enabled;
CREATE INDEX alerts_owner_idx ON alerts (owner_id);
CREATE INDEX alerts_target_idx ON alerts (target_id);

CREATE TABLE alert_recipients (
    id         uuid PRIMARY KEY,
    alert_id   uuid NOT NULL REFERENCES alerts (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('user', 'email', 'channel')),
    user_id    uuid REFERENCES users (id) ON DELETE CASCADE,
    email      text CHECK (email IS NULL OR char_length(email) <= 254),
    channel_id uuid REFERENCES delivery_channels (id) ON DELETE CASCADE,
    CHECK ((kind = 'user' AND user_id IS NOT NULL AND email IS NULL AND channel_id IS NULL)
        OR (kind = 'email' AND email IS NOT NULL AND user_id IS NULL AND channel_id IS NULL)
        OR (kind = 'channel' AND channel_id IS NOT NULL AND user_id IS NULL AND email IS NULL))
);
CREATE INDEX alert_recipients_alert_idx ON alert_recipients (alert_id);

-- Per recipient state machine: ok, firing or no_data. notified_state is what
-- the recipient was last told, which de-duplicates notices.
CREATE TABLE alert_states (
    alert_id        uuid        NOT NULL REFERENCES alerts (id) ON DELETE CASCADE,
    recipient_id    uuid        NOT NULL,
    state           text        NOT NULL DEFAULT 'ok' CHECK (state IN ('ok', 'firing', 'no_data')),
    since           timestamptz NOT NULL DEFAULT now(),
    last_value      double precision,
    evaluated_at    timestamptz NOT NULL DEFAULT now(),
    notified_state  text        NOT NULL DEFAULT 'ok' CHECK (notified_state IN ('ok', 'firing', 'no_data')),
    notified_at     timestamptz,
    PRIMARY KEY (alert_id, recipient_id)
);

-- State changes and notices, newest first. Values are shown to the owner
-- only as numbers of rows they could see; never the recipient's data.
CREATE TABLE alert_events (
    id           uuid        PRIMARY KEY,
    alert_id     uuid        NOT NULL REFERENCES alerts (id) ON DELETE CASCADE,
    recipient_id uuid        NOT NULL,
    from_state   text        NOT NULL,
    to_state     text        NOT NULL,
    -- sent, suppressed (snoozed), failed or none (state changed without a notice).
    notice       text        NOT NULL CHECK (notice IN ('sent', 'suppressed', 'failed', 'none')),
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX alert_events_alert_idx ON alert_events (alert_id, created_at DESC);

-- +goose Down
DROP TABLE alert_events;
DROP TABLE alert_states;
DROP TABLE alert_recipients;
DROP TABLE alerts;
