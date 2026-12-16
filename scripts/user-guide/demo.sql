-- Demo data for the user guide screenshots: a small web shop, fully
-- deterministic (no random()) so regenerated screenshots only change when the
-- UI does. Load into an empty database named "shop".
CREATE SCHEMA IF NOT EXISTS shop;

CREATE TABLE shop.orders (
    id          integer PRIMARY KEY,
    ordered_at  timestamptz NOT NULL,
    country     text NOT NULL,
    channel     text NOT NULL,
    status      text NOT NULL,
    amount      numeric(10, 2) NOT NULL
);

INSERT INTO shop.orders
SELECT n,
       timestamptz '2025-01-01 09:00+00' + (n * interval '7 hours 13 minutes'),
       (ARRAY['Sweden', 'Norway', 'Denmark', 'Finland', 'Germany'])[1 + (n * 7) % 5],
       (ARRAY['Web', 'Mobile app', 'Marketplace'])[1 + (n * 5) % 3],
       (ARRAY['completed', 'completed', 'completed', 'completed', 'shipped', 'returned'])[1 + (n * 11) % 6],
       round((20 + (n * 37) % 180 + (n % 7) * 3.5)::numeric, 2)
FROM generate_series(1, 1500) AS n;

CREATE TABLE shop.customers (
    id          integer PRIMARY KEY,
    name        text NOT NULL,
    country     text NOT NULL,
    created_at  date NOT NULL
);

INSERT INTO shop.customers
SELECT n,
       'Customer ' || n,
       (ARRAY['Sweden', 'Norway', 'Denmark', 'Finland', 'Germany'])[1 + (n * 3) % 5],
       date '2024-06-01' + (n * 2)
FROM generate_series(1, 300) AS n;
