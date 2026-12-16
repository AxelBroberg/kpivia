-- Scheduled delivery of paginated reports (ADR-0028, issue #318): a
-- subscription may target a report and attach it as a PDF.

-- +goose Up
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_target_kind_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_target_kind_check
    CHECK (target_kind IN ('question', 'report'));
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_format_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_format_check
    CHECK (format IN ('none', 'csv', 'xlsx', 'pdf'));

-- +goose Down
DELETE FROM report_subscriptions WHERE target_kind = 'report' OR format = 'pdf';
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_format_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_format_check
    CHECK (format IN ('none', 'csv', 'xlsx'));
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_target_kind_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_target_kind_check
    CHECK (target_kind IN ('question'));
