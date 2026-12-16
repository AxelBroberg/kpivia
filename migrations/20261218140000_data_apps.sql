-- Data apps (write-back epic): approval requests on input table rows, their
-- append-only trail and the outbox of webhook deliveries. Owned by
-- internal/dataapp. See docs/adr/0024-data-apps.md.

-- +goose Up
CREATE TABLE app_requests (
    id           uuid        PRIMARY KEY,
    -- The content item (kind app). No foreign key: the trail outlives the app.
    app_id       uuid        NOT NULL,
    table_id     uuid        NOT NULL,
    row_id       uuid        NOT NULL,
    state        text        NOT NULL CHECK (state IN ('pending', 'approved', 'rejected')),
    submitted_by uuid        NOT NULL,
    assignee_id  uuid,
    decided_by   uuid,
    decided_at   timestamptz,
    version      integer     NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
-- One open request per row and app.
CREATE UNIQUE INDEX app_requests_open_idx ON app_requests (app_id, row_id) WHERE state = 'pending';
CREATE INDEX app_requests_list_idx ON app_requests (app_id, state, id);

COMMENT ON TABLE app_requests IS 'Approval requests of data apps (internal/dataapp); every change is also a row of app_request_events.';

CREATE TABLE app_request_events (
    seq         bigserial   PRIMARY KEY,
    request_id  uuid        NOT NULL REFERENCES app_requests (id) ON DELETE RESTRICT,
    action      text        NOT NULL CHECK (action IN ('submit', 'approve', 'reject', 'comment', 'assign')),
    actor_id    uuid        NOT NULL,
    comment     text        NOT NULL DEFAULT '' CHECK (length(comment) <= 2000),
    assignee_id uuid,
    at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX app_request_events_request_idx ON app_request_events (request_id, seq);

COMMENT ON TABLE app_request_events IS 'Immutable trail of approval requests: ids, action and bounded comment, never row values.';

-- +goose StatementBegin
CREATE FUNCTION app_request_events_guard() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'app_request_events is append-only' USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER app_request_events_guard BEFORE UPDATE OR DELETE ON app_request_events
    FOR EACH ROW EXECUTE FUNCTION app_request_events_guard();
CREATE TRIGGER app_request_events_no_truncate BEFORE TRUNCATE ON app_request_events
    FOR EACH STATEMENT EXECUTE FUNCTION app_request_events_guard();

-- Webhook deliveries, written in the transaction of the action that caused
-- them and sent by a worker, at least once, with backoff.
CREATE TABLE app_outbox (
    id         uuid        PRIMARY KEY,
    request_id uuid        NOT NULL REFERENCES app_requests (id) ON DELETE CASCADE,
    event_seq  bigint      NOT NULL,
    webhook_id text        NOT NULL,
    url        text        NOT NULL,
    event      text        NOT NULL,
    payload    jsonb       NOT NULL,
    state      text        NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'sent', 'failed')),
    attempts   integer     NOT NULL DEFAULT 0,
    next_at    timestamptz NOT NULL DEFAULT now(),
    last_error text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    done_at    timestamptz
);
CREATE INDEX app_outbox_due_idx ON app_outbox (next_at) WHERE state = 'pending';

COMMENT ON TABLE app_outbox IS 'Outbound webhook deliveries of data apps; sent through the delivery egress policy.';

-- +goose Down
DROP TABLE app_outbox;
DROP TRIGGER app_request_events_no_truncate ON app_request_events;
DROP TRIGGER app_request_events_guard ON app_request_events;
DROP FUNCTION app_request_events_guard();
DROP TABLE app_request_events;
DROP TABLE app_requests;
