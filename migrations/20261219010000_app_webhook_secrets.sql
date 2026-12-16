-- Signing secrets of data app webhooks (ADR-0024). The secret is encrypted
-- with internal/crypto and never returned by the API after it is created.

-- +goose Up
CREATE TABLE app_webhook_secrets (
    id         uuid        PRIMARY KEY,
    app_id     uuid        NOT NULL,
    webhook_id text        NOT NULL,
    secret     bytea       NOT NULL,
    created_by uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (app_id, webhook_id)
);

COMMENT ON TABLE app_webhook_secrets IS 'Encrypted signing secrets of data app webhooks (internal/dataapp).';

-- +goose Down
DROP TABLE app_webhook_secrets;
