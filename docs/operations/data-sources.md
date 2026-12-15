# Connecting data sources

Kpivia only ever reads from your databases. Give it a dedicated login with
read-only privileges; Kpivia adds its own protections on top, but the
database's own permissions are the strongest guarantee.

| Engine | Connector | Kpivia's own read-only enforcement | Cancellation |
| --- | --- | --- | --- |
| PostgreSQL and compatibles | `postgres` | READ ONLY transaction per query, `default_transaction_read_only`, rollback | cancel request |
| MySQL, MariaDB | `mysql` | session reset to READ ONLY before every query, READ ONLY transaction, no multi-statements or `LOCAL INFILE` | `KILL QUERY` |
| SQL Server, Azure SQL | `mssql` | none in the engine; every query runs in a transaction that is rolled back | TDS attention |
| ClickHouse | `clickhouse` | `readonly = 2` on every query (no writes or DDL, and `readonly` cannot be lowered) | native cancel packet |
| DuckDB | `duckdb` | file opened `READ_ONLY`, external access disabled, configuration locked | interrupt |
| SQLite | `sqlite` | file opened `mode=ro` with `query_only` | interrupt |

## Recommended grants

PostgreSQL:

```sql
CREATE ROLE kpivia_reader LOGIN PASSWORD '...';
GRANT CONNECT ON DATABASE analytics TO kpivia_reader;
GRANT USAGE ON SCHEMA public TO kpivia_reader;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO kpivia_reader;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO kpivia_reader;
```

MySQL / MariaDB:

```sql
CREATE USER 'kpivia_reader'@'%' IDENTIFIED BY '...';
GRANT SELECT, SHOW VIEW ON analytics.* TO 'kpivia_reader'@'%';
```

SQL Server (no read-only session mode exists, so the grant matters most):

```sql
CREATE LOGIN kpivia_reader WITH PASSWORD = '...';
USE analytics;
CREATE USER kpivia_reader FOR LOGIN kpivia_reader;
ALTER ROLE db_datareader ADD MEMBER kpivia_reader;
GRANT VIEW DEFINITION TO kpivia_reader;
```

ClickHouse (native protocol, port 9440 with TLS or 9000 without):

```sql
CREATE USER kpivia_reader IDENTIFIED WITH sha256_password BY '...';
GRANT SELECT, SHOW TABLES, SHOW COLUMNS ON analytics.* TO kpivia_reader;
```

Do not give the ClickHouse user a profile with `readonly = 1`: Kpivia sends
settings with each query (`readonly = 2`, `max_execution_time`,
`join_use_nulls = 1`, `cast_string_to_date_time_mode = 'best_effort'`),
which `readonly = 1` rejects. Leave out grants for table functions and
external sources (`CREATE TEMPORARY TABLE`, `URL`, `REMOTE`, `S3`, `FILE`
and similar), so that SQL run through Kpivia cannot make the ClickHouse
server fetch other hosts or files.

SQLite and DuckDB files must be inside the server's data directory; the
path is given relative to it. DuckDB sources cannot read other files, URLs
or object stores, attach databases or load extensions, and each source is
limited to 1 GB of memory and 4 threads by default (`memory_limit` and
`threads` options). DuckDB needs a binary built with cgo, which is the
default for the release images.

## Network

- TLS defaults to `verify-full`. You can pin a CA certificate per source and
  use client certificates. `require` encrypts without verifying and
  `disable` sends plaintext: use them only on trusted networks.
- SSH tunnels need the bastion's host key (`ssh-ed25519 AAAA...`); Kpivia
  never trusts an unknown host key.
- Egress policy: Kpivia never connects to link-local or cloud metadata
  addresses (169.254.0.0/16, fe80::/10, fd00:ec2::254 and similar). Every
  resolved address is checked and the checked address is dialled.

## Limits

Each source has a bounded connection pool, a statement timeout (default
2 minutes), a row limit (default 100,000, results beyond it are marked
truncated) and a maximum number of concurrent queries (default 5; further
queries wait up to 30 seconds, then fail as busy).
