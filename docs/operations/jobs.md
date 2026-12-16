# Background jobs and process roles

Kpivia runs background work (schema sync, and later schedules, alerts and
exports) on [River](https://riverqueue.com), a job queue that lives in the
metadata PostgreSQL database. There is no separate queue service: River's
tables are created by `kpivia migrate` like every other table.

## Process roles

| Variable                  | Default      | Meaning                                                                                                                    |
| ------------------------- | ------------ | -------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_ROLES`            | `web,worker` | `web` serves the API and UI, `worker` works background jobs. A process without `web` serves only `/healthz` and `/readyz`. |
| `KPIVIA_JOBS_MAX_WORKERS` | `10`         | Jobs one worker process works at once.                                                                                     |

A single process with both roles suits most installations. To scale API
traffic and background work separately, run some replicas with
`KPIVIA_ROLES=web` and others with `KPIVIA_ROLES=worker`. Every process can
enqueue jobs. Periodic jobs are scheduled by the elected leader among the
worker processes, so they run once however many workers there are.

Readiness (`/readyz`) includes a `jobs` check: the queue tables must be
reachable. If a worker process cannot start its workers, the process exits
with an error, so the orchestrator restarts it.

Jobs that fail are retried with backoff. Failures are logged with the job
kind, ID and attempt, never with the job's arguments.

## For developers

- Register workers in `internal/app` (`app.WithJobs`, or on the registry in
  `app.New` for internal modules) with `jobs.Register` and
  `Registry.Periodic`. Enqueue with `Client.Insert`, or `Client.InsertTx`
  to enqueue in the same transaction as the change that needs the job.
- Job arguments are stored in the database: pass IDs only, never secrets or
  personal data.

## Upgrading River

River's schema is applied as goose migrations generated from
`river migrate-get`, one file per River migration version, because River
runs each version in its own transaction. When a River upgrade adds
migration versions:

1. Bump `github.com/riverqueue/river` and `riverdriver/riverpgxv5` in
   `go.mod` and `github.com/riverqueue/river/cmd/river` in `tools/go.mod` to
   the same version.
2. Generate only the new versions with a current UTC timestamp prefix, for
   example `scripts/river-migrations.sh 202703011200 9 9`.
3. Commit the new files. Never edit or regenerate migrations that have
   already been released.
