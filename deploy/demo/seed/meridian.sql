-- Meridian Tech: a fictional B2B technology reseller used for the public demo.
-- Fully deterministic (no random()): every nightly reset gives the same data.
-- Loaded into the "meridian" database by bin/seed.sh as the owner; the
-- read-only role meridian_ro gets SELECT only.
DROP SCHEMA IF EXISTS meridian CASCADE;
CREATE SCHEMA meridian;

CREATE TABLE meridian.products (
    id          integer PRIMARY KEY,
    name        text NOT NULL,
    category    text NOT NULL,
    unit_price  numeric(10, 2) NOT NULL
);
INSERT INTO meridian.products VALUES
 (1, 'Atlas Laptop 14',        'Hardware', 1290.00),
 (2, 'Atlas Laptop 16 Pro',    'Hardware', 2190.00),
 (3, 'Orbit Dock',             'Hardware',  249.00),
 (4, 'Vertex 27" Display',     'Hardware',  449.00),
 (5, 'Beacon Wi-Fi 7 Access Point', 'Hardware', 399.00),
 (6, 'Meridian Cloud Backup',  'Software',   19.00),
 (7, 'Meridian Endpoint Security', 'Software', 34.00),
 (8, 'Meridian Collaboration Suite', 'Software', 22.00),
 (9, 'Onboarding Package',     'Services',  1800.00),
 (10, 'Managed IT (per month)', 'Services', 2400.00),
 (11, 'Security Audit',        'Services',  6500.00),
 (12, 'Training Day',          'Services',   950.00);

CREATE TABLE meridian.customers (
    id          integer PRIMARY KEY,
    name        text NOT NULL,
    segment     text NOT NULL,
    country     text NOT NULL,
    region      text NOT NULL,
    created_at  date NOT NULL
);
INSERT INTO meridian.customers
SELECT n,
       (ARRAY['Nordic','Bright','Summit','Harbor','Cedar','Iron','Lumen','Falcon','Quartz','Polar','Alder','Vega'])[1 + n % 12]
         || ' ' ||
       (ARRAY['Logistics','Foods','Health','Bank','Retail','Energy','Studios','Labs','Construction','Media'])[1 + (n * 7 / 12) % 10]
         || ' ' ||
       (ARRAY['AB','GmbH','A/S','Oy','BV','AS'])[1 + n % 6],
       (ARRAY['SMB','SMB','Mid-market','Mid-market','Enterprise'])[1 + (n * 3) % 5],
       (ARRAY['Sweden','Norway','Denmark','Finland','Germany','Netherlands'])[1 + n % 6],
       (ARRAY['Nordics','Nordics','Nordics','Nordics','DACH','Benelux'])[1 + n % 6],
       date '2023-01-01' + ((n * 5) % 700)
FROM generate_series(1, 480) AS n;

CREATE TABLE meridian.orders (
    id            integer PRIMARY KEY,
    ordered_at    timestamptz NOT NULL,
    customer_id   integer NOT NULL REFERENCES meridian.customers (id),
    customer      text NOT NULL,
    segment       text NOT NULL,
    country       text NOT NULL,
    region        text NOT NULL,
    product       text NOT NULL,
    category      text NOT NULL,
    channel       text NOT NULL,
    status        text NOT NULL,
    quantity      integer NOT NULL,
    amount        numeric(12, 2) NOT NULL,
    cost          numeric(12, 2) NOT NULL
);
INSERT INTO meridian.orders
SELECT o.n,
       o.ts,
       c.id, c.name, c.segment, c.country, c.region,
       p.name, p.category,
       (ARRAY['Direct sales','Direct sales','Partner','Web shop','Partner'])[1 + (o.n * 3) % 5],
       (ARRAY['completed','completed','completed','completed','completed','shipped','returned','cancelled'])[1 + (o.n * 13) % 8],
       o.q,
       round((p.unit_price * o.q * (CASE c.segment WHEN 'Enterprise' THEN 0.9 WHEN 'Mid-market' THEN 0.95 ELSE 1 END))::numeric, 2),
       round((p.unit_price * o.q * (CASE p.category WHEN 'Hardware' THEN 0.72 WHEN 'Software' THEN 0.25 ELSE 0.55 END))::numeric, 2)
FROM (
    SELECT n,
           -- 24 months to the end of November 2026, busier towards the end and in Q4.
           timestamptz '2025-01-01 08:00+00'
             + ((n * 1.0 / 9000) ^ 0.85 * 700 * interval '1 day')
             + ((n * 37) % 600) * interval '1 minute' AS ts,
           1 + (n * 17) % 9 AS q,
           1 + (n * 31) % 480 AS cust,
           1 + (n * 11 + n / 7) % 12 AS prod
    FROM generate_series(1, 9000) AS n
) o
JOIN meridian.customers c ON c.id = o.cust
JOIN meridian.products  p ON p.id = o.prod;

CREATE INDEX ON meridian.orders (ordered_at);

GRANT USAGE ON SCHEMA meridian TO meridian_ro;
GRANT SELECT ON ALL TABLES IN SCHEMA meridian TO meridian_ro;
