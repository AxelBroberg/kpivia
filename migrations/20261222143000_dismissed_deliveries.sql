-- Lets an administrator dismiss a failed delivery from the problem list
-- (internal/platform/opsalert).

-- +goose Up
ALTER TABLE report_deliveries ADD COLUMN dismissed_at timestamptz;

-- +goose Down
ALTER TABLE report_deliveries DROP COLUMN dismissed_at;
