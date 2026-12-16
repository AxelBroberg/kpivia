# Metadata database (PostgreSQL)

Kpivia stores all of its own state (metadata, sessions, jobs, audit log) in one PostgreSQL database (ADR-0002). This page covers what operators need to set up and run it. Customer data sources are configured separately inside Kpivia and are not discussed here.

## Requirements

- PostgreSQL 16 or newer; 18 is recommended and is what the integration tests use.
- The `pg_trgm` extension (shipped with PostgreSQL's contrib package, included in the official images and all major managed services). It is a trusted extension, so the migration role can install it without superuser rights.
- One database for Kpivia, for example `kpivia`, in UTF-8.

## Connection settings

All settings are `KPIVIA_DATABASE_*` environment variables; the full list with defaults is in [`internal/platform/config/config.go`](../../internal/platform/config/config.go).

| Variable                                                    | Default               | Notes                                                                                                                                                                                 |
| ----------------------------------------------------------- | --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_DATABASE_URL`                                       | (required)            | `postgres://user:password@host:5432/kpivia` or `host=... user=...`. Standard libpq variables such as `PGPASSWORD` and `~/.pgpass` also work, which keeps the password out of the URL. |
| `KPIVIA_DATABASE_MIGRATE_URL`                               | `KPIVIA_DATABASE_URL` | Separate role for migrations; see below.                                                                                                                                              |
| `KPIVIA_DATABASE_SSLMODE`                                   | see below             | Overrides `sslmode` in both URLs.                                                                                                                                                     |
| `KPIVIA_DATABASE_MAX_CONNS` / `_MIN_CONNS`                  | 10 / 0                | Per replica. Keep `max_connections` above replicas × `MAX_CONNS` plus headroom for migrations, backups and administration.                                                            |
| `KPIVIA_DATABASE_MAX_CONN_LIFETIME` / `_MAX_CONN_IDLE_TIME` | 1h / 30m              | Recycling connections spreads load after failovers.                                                                                                                                   |
| `KPIVIA_DATABASE_STATEMENT_TIMEOUT`                         | 30s                   | Server-side `statement_timeout` for the application pool. Migrations run without it.                                                                                                  |
| `KPIVIA_DATABASE_CONNECT_TIMEOUT`                           | 5s                    | One connection attempt.                                                                                                                                                               |
| `KPIVIA_DATABASE_STARTUP_TIMEOUT`                           | 30s                   | How long `serve` and `migrate` keep retrying an unreachable server before exiting with an error. Authentication errors, unknown databases and TLS errors fail at once.                |
| `KPIVIA_DATABASE_AUTO_MIGRATE`                              | false                 | Apply pending migrations when `serve` starts.                                                                                                                                         |

Kpivia never logs the DSN or the password; logs and errors name the target as `user@host:port/database`.

### TLS

The `sslmode` used is, in order: `KPIVIA_DATABASE_SSLMODE`, the `sslmode` in the DSN, `PGSSLMODE`, and otherwise `verify-full`. By default Kpivia therefore requires TLS and verifies the server certificate and host name against the system trust store. For a private CA add `sslrootcert=/path/to/ca.pem` to the DSN. Use `sslmode=disable` only for a database on the same host or a trusted private network, for example in local development (`make dev` sets it for `localhost`).

## Roles: least privilege

The application role must not be a superuser, must not own the schema, and needs no DDL rights. Migrations need more: they create and alter tables and install extensions. Kpivia supports a separate migration role through `KPIVIA_DATABASE_MIGRATE_URL`, used by `kpivia migrate` and by auto-migration; without it both use `KPIVIA_DATABASE_URL`.

Recommended set-up, run once as an administrator (an integration test checks exactly this set-up):

```sql
CREATE ROLE kpivia_owner LOGIN PASSWORD '...' NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE kpivia_app   LOGIN PASSWORD '...' NOSUPERUSER NOCREATEDB NOCREATEROLE;

CREATE DATABASE kpivia OWNER kpivia_owner ENCODING 'UTF8';
REVOKE ALL ON DATABASE kpivia FROM PUBLIC;
GRANT CONNECT ON DATABASE kpivia TO kpivia_app;

\connect kpivia
-- Since PostgreSQL 15 the public schema belongs to the database owner and
-- PUBLIC cannot create objects in it.
GRANT USAGE ON SCHEMA public TO kpivia_app;
ALTER DEFAULT PRIVILEGES FOR ROLE kpivia_owner IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO kpivia_app;
ALTER DEFAULT PRIVILEGES FOR ROLE kpivia_owner IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO kpivia_app;
```

Then run Kpivia with `KPIVIA_DATABASE_URL` for `kpivia_app` and `KPIVIA_DATABASE_MIGRATE_URL` for `kpivia_owner`. The default privileges also give the application read access to the migration bookkeeping table (`goose_db_version`), which `serve` uses to check that the schema is current. Migrations narrow privileges further where the design requires it: the audit log tables lose `UPDATE`, `DELETE` and `TRUNCATE` for every role other than the migration role (see [audit.md](audit.md)).

A single non-superuser role that owns the database also works and is fine for small installations; it simply gives the running server more rights than it needs.

## Migrations

Migrations are SQL files in [`migrations/`](../../migrations) embedded in the binary; a given Kpivia version always knows exactly which schema it needs.

```sh
kpivia migrate status   # list migrations and whether they are applied
kpivia migrate up       # apply all pending migrations
kpivia migrate down     # roll back the most recent migration
```

- **When migrations run.** Either run `kpivia migrate up` before starting the new version (for example a Kubernetes Job or Helm hook, or a one-shot compose service), or set `KPIVIA_DATABASE_AUTO_MIGRATE=true` so each replica migrates on start. If neither has happened, `serve` refuses to start with a clear message instead of running against an outdated schema.
- **Concurrency.** Every migration run takes a PostgreSQL session advisory lock (key `0x6b70697669616d67`). Replicas that start together queue behind each other (for up to 30 minutes); exactly one applies each migration.
- **Upgrades.** Take a backup first. Migrations are written to stay compatible with the previous release where possible (expand, then contract in a later release) so that rolling upgrades work.
- **Rollback.** `migrate down` exists for development and emergencies. Downgrading in production means restoring the pre-upgrade backup, because a down migration cannot bring back dropped data.

## Backups

The metadata database is the whole state of a Kpivia installation (apart from optional export storage), so back it up like any production database:

- Use continuous archiving with point-in-time recovery (pgBackRest, Barman, WAL-G or your managed service's equivalent), plus periodic `pg_dump -Fc kpivia` logical dumps for portability.
- Encrypt backups and store them off-site with restricted access. Secrets that Kpivia stores in the database (data source credentials, tokens) are envelope-encrypted with a key-encryption key kept outside the database (see the [security design](../security-compliance.md)); back that key up separately, because a database backup without it cannot decrypt those secrets.
- Choose and document RPO and RTO, and test restores regularly (ISO/IEC 27001 A.8.13; NIS2 Art. 21 business continuity). A restore test should start Kpivia against the restored database and check `/readyz`.
- **Quick backup and restore.** `kpivia backup [-o file]` writes a `pg_dump` custom-format dump of `KPIVIA_DATABASE_URL` (mode 0600, never overwrites) and `kpivia restore -yes <file>` loads one with `pg_restore --clean`. Both need the PostgreSQL client tools on the `PATH` (the container image does not ship them; run them from a host or sidecar that has them) and pass the password through the environment, not the command line. After a restore, run `kpivia migrate up` with the release you are restoring for, then check `/readyz`. Stop all Kpivia processes before restoring.
- Take a backup before every upgrade.

## Troubleshooting

- `TLS connection failed ... server refused TLS connection`: the server has no TLS configured. Configure TLS on the server, or set `sslmode=disable` if the network path is trusted.
- `x509: certificate signed by unknown authority`: add `sslrootcert=` with your CA to the DSN.
- `unreachable (N attempts ...)`: the server did not answer within `KPIVIA_DATABASE_STARTUP_TIMEOUT`. Check host, port, network policies and that the server is running.
- `database schema is out of date`: run `kpivia migrate up`, or enable auto-migration.
