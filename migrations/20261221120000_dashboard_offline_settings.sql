-- Offline dashboard snapshots (issue #169, ADR-0030). A snapshot puts the
-- rendered data of a dashboard on a user's device, so it is off for every
-- dashboard until an administrator turns it on here. The table holds only the
-- decision, never data.

-- +goose Up
CREATE TABLE dashboard_offline_settings (
    dashboard_id     uuid        PRIMARY KEY REFERENCES content_items (id) ON DELETE CASCADE,
    enabled          boolean     NOT NULL DEFAULT false,
    -- Dashboards whose data the viewer's row or column policies (ADR-0007)
    -- restrict are excluded unless this is set as well.
    allow_restricted boolean     NOT NULL DEFAULT false,
    updated_by       text        NOT NULL DEFAULT '',
    updated_at       timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE dashboard_offline_settings IS 'Per-dashboard opt-in for encrypted offline snapshots on devices (internal/content, ADR-0030).';

-- +goose Down
DROP TABLE dashboard_offline_settings;
