#!/bin/sh
# Runs once, when the database cluster is first created. Creates the fictional
# company's database and a read-only role Kpivia uses to query it.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres <<SQL
CREATE DATABASE meridian;
CREATE ROLE meridian_ro LOGIN PASSWORD '${DEMO_RO_PASSWORD}' NOSUPERUSER NOCREATEDB NOCREATEROLE CONNECTION LIMIT 20;
ALTER ROLE meridian_ro SET default_transaction_read_only = on;
ALTER ROLE meridian_ro SET statement_timeout = '15s';
REVOKE ALL ON DATABASE meridian FROM PUBLIC;
GRANT CONNECT ON DATABASE meridian TO meridian_ro;
SQL
