-- Refresh pipeline state of extract definitions (issue #135, ADR-0010).

-- +goose Up
ALTER TABLE extract_definitions
    ADD COLUMN consecutive_failures integer     NOT NULL DEFAULT 0 CHECK (consecutive_failures >= 0),
    ADD COLUMN refresh_started_at   timestamptz,
    -- Rows loaded so far by a running refresh; updated every few seconds.
    ADD COLUMN progress_rows        bigint      NOT NULL DEFAULT 0 CHECK (progress_rows >= 0),
    -- Set by the API; the running refresh notices it and stops.
    ADD COLUMN cancel_requested     boolean     NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE extract_definitions
    DROP COLUMN consecutive_failures,
    DROP COLUMN refresh_started_at,
    DROP COLUMN progress_rows,
    DROP COLUMN cancel_requested;
