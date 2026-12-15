-- Tamper-evident audit log (issue #15). See internal/audit for the hash
-- chain format and docs/operations/audit.md for operations.
--
-- audit_events is append-only: triggers reject UPDATE, DELETE and TRUNCATE
-- for every role (including the table owner, short of dropping the trigger),
-- and the grants the application role received through default privileges
-- are reduced to SELECT and INSERT. Each row stores
-- hash = SHA-256(prev_hash || canonical event), so `kpivia audit verify`
-- detects edits, deletions and reordering even by someone who bypassed the
-- triggers, as long as the head or an exported copy is trusted.
--
-- Personal data (actor name, client IP, user agent) lives in
-- audit_event_personal, committed to by a salted digest inside the hashed
-- event. Deleting a personal row pseudonymises the event (GDPR Art. 17)
-- without breaking the chain.

-- +goose Up
CREATE TABLE audit_events (
    seq             bigint      PRIMARY KEY CHECK (seq > 0),
    id              uuid        NOT NULL UNIQUE,
    occurred_at     timestamptz NOT NULL,
    actor_type      text        NOT NULL,
    actor_id        text        NOT NULL,
    action          text        NOT NULL,
    target_type     text        NOT NULL,
    target_id       text        NOT NULL,
    outcome         text        NOT NULL CHECK (outcome IN ('success', 'failure', 'denied')),
    request_id      text        NOT NULL,
    trace_id        text        NOT NULL,
    -- Canonical JSON object exactly as hashed; text, not jsonb, because jsonb
    -- normalises its input. Cast to jsonb to query it.
    details         text        NOT NULL CHECK (details IS JSON OBJECT),
    -- Hex SHA-256 of the salted personal data, or '' if there was none.
    personal_digest text        NOT NULL,
    prev_hash       bytea       NOT NULL CHECK (length(prev_hash) = 32),
    hash            bytea       NOT NULL CHECK (length(hash) = 32),
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_events_occurred_at_idx ON audit_events (occurred_at);
CREATE INDEX audit_events_actor_idx ON audit_events (actor_type, actor_id, seq);
CREATE INDEX audit_events_target_idx ON audit_events (target_type, target_id, seq);
CREATE INDEX audit_events_action_idx ON audit_events (action, seq);

COMMENT ON TABLE audit_events IS 'Append-only, hash-chained audit trail; see internal/audit.';

CREATE TABLE audit_event_personal (
    seq        bigint      PRIMARY KEY REFERENCES audit_events (seq),
    salt       bytea       NOT NULL CHECK (length(salt) = 16),
    actor_name text        NOT NULL,
    client_ip  text        NOT NULL,
    user_agent text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE audit_event_personal IS
    'Personal data of audit events; rows are deleted to pseudonymise, never updated.';

-- The chain head: the last sequence number and hash. Appenders lock this row,
-- which serialises appends, and verification compares it with the last event
-- to detect a truncated tail.
CREATE TABLE audit_chain_head (
    singleton  boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    seq        bigint      NOT NULL CHECK (seq >= 0),
    hash       bytea       NOT NULL CHECK (length(hash) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO audit_chain_head (seq, hash) VALUES (0, '\x0000000000000000000000000000000000000000000000000000000000000000');

-- +goose StatementBegin
CREATE FUNCTION audit_reject_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit log is append-only: % on % is not allowed', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER audit_events_append_only
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_reject_change();
CREATE TRIGGER audit_events_no_truncate
    BEFORE TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION audit_reject_change();
CREATE TRIGGER audit_event_personal_no_update
    BEFORE UPDATE ON audit_event_personal
    FOR EACH ROW EXECUTE FUNCTION audit_reject_change();
CREATE TRIGGER audit_event_personal_no_truncate
    BEFORE TRUNCATE ON audit_event_personal
    FOR EACH STATEMENT EXECUTE FUNCTION audit_reject_change();
CREATE TRIGGER audit_chain_head_no_delete
    BEFORE DELETE ON audit_chain_head
    FOR EACH ROW EXECUTE FUNCTION audit_reject_change();
CREATE TRIGGER audit_chain_head_no_truncate
    BEFORE TRUNCATE ON audit_chain_head
    FOR EACH STATEMENT EXECUTE FUNCTION audit_reject_change();

-- Least privilege: whatever the default privileges granted (see
-- docs/operations/database.md), other roles may only read and append events.
-- +goose StatementBegin
DO $$
DECLARE
    g record;
BEGIN
    FOR g IN
        SELECT DISTINCT grantee, table_name
        FROM information_schema.role_table_grants
        WHERE table_schema = current_schema()
          AND table_name IN ('audit_events', 'audit_event_personal', 'audit_chain_head')
          AND grantee NOT IN (current_user, 'PUBLIC')
    LOOP
        IF g.table_name = 'audit_events' THEN
            EXECUTE format('REVOKE UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER ON %I FROM %I',
                g.table_name, g.grantee);
        ELSE
            EXECUTE format('REVOKE TRUNCATE, REFERENCES, TRIGGER ON %I FROM %I', g.table_name, g.grantee);
        END IF;
    END LOOP;
END;
$$;
-- +goose StatementEnd
REVOKE UPDATE, DELETE, TRUNCATE ON audit_events FROM PUBLIC;

-- +goose Down
DROP TABLE audit_chain_head;
DROP TABLE audit_event_personal;
DROP TABLE audit_events;
DROP FUNCTION audit_reject_change();
