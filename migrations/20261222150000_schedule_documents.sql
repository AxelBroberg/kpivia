-- A scheduled delivery may send a document, as a PDF of all its report tabs.

-- +goose Up
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_target_kind_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_target_kind_check
    CHECK (target_kind IN ('question', 'report', 'document'));

-- +goose Down
DELETE FROM report_subscriptions WHERE target_kind = 'document';
ALTER TABLE report_subscriptions DROP CONSTRAINT report_subscriptions_target_kind_check;
ALTER TABLE report_subscriptions ADD CONSTRAINT report_subscriptions_target_kind_check
    CHECK (target_kind IN ('question', 'report'));
