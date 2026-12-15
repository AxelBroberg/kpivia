-- Audit log export cursors (issue #15): for each SIEM sink, the sequence
-- number of the last event delivered. Exporters lock their row while they
-- send, so several replicas never export the same batch concurrently, and
-- delivery resumes after restarts (at least once, in order).

-- +goose Up
CREATE TABLE audit_export_cursors (
    sink       text        PRIMARY KEY,
    seq        bigint      NOT NULL DEFAULT 0 CHECK (seq >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE audit_export_cursors IS 'Last audit event delivered to each export sink.';

-- +goose Down
DROP TABLE audit_export_cursors;
