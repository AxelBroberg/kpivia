-- Schedules that a cron expression cannot say (every N days, weeks or months,
-- the last weekday of a month, start and end dates). A row has a rule or a
-- cron expression.

-- +goose Up
ALTER TABLE report_subscriptions ADD COLUMN rule jsonb;
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_cron_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_cron_check
    CHECK ((rule IS NULL AND char_length(cron) BETWEEN 9 AND 100) OR (rule IS NOT NULL AND cron = ''));
ALTER TABLE alerts ADD COLUMN rule jsonb;
ALTER TABLE alerts DROP CONSTRAINT alerts_cron_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_cron_check
    CHECK ((rule IS NULL AND char_length(cron) BETWEEN 9 AND 100) OR (rule IS NOT NULL AND cron = ''));

-- +goose Down
DELETE FROM alerts WHERE rule IS NOT NULL;
ALTER TABLE alerts DROP CONSTRAINT alerts_cron_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_cron_check CHECK (char_length(cron) BETWEEN 9 AND 100);
ALTER TABLE alerts DROP COLUMN rule;
DELETE FROM report_subscriptions WHERE rule IS NOT NULL;
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_cron_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_cron_check CHECK (char_length(cron) BETWEEN 9 AND 100);
ALTER TABLE report_subscriptions DROP COLUMN rule;
