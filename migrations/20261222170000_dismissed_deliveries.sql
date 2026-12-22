-- Lets an administrator dismiss a failed delivery from the problem list
-- (internal/platform/opsalert). IF NOT EXISTS: this first shipped as version
-- 20261222143000, so some databases already have the column.

-- +goose Up
ALTER TABLE report_deliveries ADD COLUMN IF NOT EXISTS dismissed_at timestamptz;

-- +goose Down
ALTER TABLE report_deliveries DROP COLUMN IF EXISTS dismissed_at;
