-- Seat metering (issue #185), see internal/seats. One row: when the licensed
-- seats were first exceeded, which starts the 14-day courtesy window after
-- which only new activations are refused.

-- +goose Up
CREATE TABLE seat_state (
    singleton  boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    -- NULL while usage is within the licensed seats.
    over_since timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO seat_state (singleton) VALUES (true);

COMMENT ON TABLE seat_state IS 'Seat metering state of the license; see internal/seats.';

-- +goose Down
DROP TABLE seat_state;
