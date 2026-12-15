-- Audit log retention (issue #15). Old events are removed only as a
-- prefix of the chain, only through audit_prune(), and never younger than
-- 30 days. Each prune stores a checkpoint (the sequence number and hash of
-- the last removed event) so that verification continues from it.
--
-- audit_prune is SECURITY DEFINER: it runs as the migration role, which
-- owns the tables, so the application role can prune without holding
-- DELETE on audit_events itself.

-- +goose Up
CREATE TABLE audit_checkpoints (
    seq         bigint      PRIMARY KEY CHECK (seq > 0),
    hash        bytea       NOT NULL CHECK (length(hash) = 32),
    occurred_at timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE audit_checkpoints IS
    'Last event removed by each audit retention run; verification starts after the latest.';

CREATE TRIGGER audit_checkpoints_append_only
    BEFORE UPDATE OR DELETE ON audit_checkpoints
    FOR EACH ROW EXECUTE FUNCTION audit_reject_change();
CREATE TRIGGER audit_checkpoints_no_truncate
    BEFORE TRUNCATE ON audit_checkpoints
    FOR EACH STATEMENT EXECUTE FUNCTION audit_reject_change();

-- Deletes are allowed only while audit_prune runs (it sets the flag for its
-- own transaction). Other roles lack DELETE on audit_events anyway.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_reject_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('kpivia.audit_prune', true) = 'on'
       AND TG_TABLE_NAME IN ('audit_events', 'audit_event_personal') THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'audit log is append-only: % on % is not allowed', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION audit_prune(cutoff timestamptz) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER AS $$
DECLARE
    keep_from bigint;
    last_seq  bigint;
    last_hash bytea;
    last_at   timestamptz;
    removed   bigint;
BEGIN
    IF cutoff > now() - interval '30 days' THEN
        RAISE EXCEPTION 'audit events must be kept for at least 30 days'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    -- One prune at a time.
    LOCK TABLE audit_checkpoints IN EXCLUSIVE MODE;

    -- Remove the longest prefix of the chain that is entirely older than
    -- the cutoff: timestamps are supplied by callers and need not be
    -- strictly ordered, and a gap in the middle would break the chain.
    SELECT seq INTO keep_from FROM audit_events WHERE occurred_at >= cutoff ORDER BY seq LIMIT 1;
    IF keep_from IS NULL THEN
        SELECT max(seq) + 1 INTO keep_from FROM audit_events;
    END IF;
    IF keep_from IS NULL THEN
        RETURN 0; -- no events
    END IF;
    SELECT seq, hash, occurred_at INTO last_seq, last_hash, last_at
    FROM audit_events WHERE seq < keep_from ORDER BY seq DESC LIMIT 1;
    IF last_seq IS NULL THEN
        RETURN 0;
    END IF;

    PERFORM set_config('kpivia.audit_prune', 'on', true);
    DELETE FROM audit_event_personal WHERE seq <= last_seq;
    DELETE FROM audit_events WHERE seq <= last_seq;
    GET DIAGNOSTICS removed = ROW_COUNT;
    PERFORM set_config('kpivia.audit_prune', 'off', true);

    INSERT INTO audit_checkpoints (seq, hash, occurred_at) VALUES (last_seq, last_hash, last_at);
    RETURN removed;
END;
$$;
-- +goose StatementEnd

-- A SECURITY DEFINER function must not resolve names through a search_path
-- the caller controls. Pin it to this schema, and let only roles that may
-- append audit events (the application) call it.
-- +goose StatementBegin
DO $$
DECLARE
    g record;
BEGIN
    EXECUTE format('ALTER FUNCTION audit_prune(timestamptz) SET search_path = %I, pg_temp', current_schema());
    REVOKE ALL ON FUNCTION audit_prune(timestamptz) FROM PUBLIC;
    FOR g IN
        SELECT DISTINCT grantee FROM information_schema.role_table_grants
        WHERE table_schema = current_schema() AND table_name = 'audit_events'
          AND privilege_type = 'INSERT' AND grantee NOT IN (current_user, 'PUBLIC')
    LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION audit_prune(timestamptz) TO %I', g.grantee);
        EXECUTE format('GRANT SELECT ON audit_checkpoints TO %I', g.grantee);
        EXECUTE format('REVOKE INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER ON audit_checkpoints FROM %I', g.grantee);
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION audit_prune(timestamptz);
DROP TABLE audit_checkpoints;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_reject_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit log is append-only: % on % is not allowed', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd
