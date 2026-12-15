# Performance and load testing

## Budgets

| Area | Target | Enforced by |
|---|---|---|
| API (metadata) | p95 < 150 ms at 200 req/s per replica | k6 `api.js` |
| Dashboard load (warm cache, 12 tiles) | first tile < 1 s, all tiles < 2 s | k6 `dashboard.js` |
| Query builder to SQL compile | < 20 ms | Go benchmarks and tests in `internal/semantic` |
| SPA initial load | < 250 KB gzip critical JS | bundle size check in the web CI job |
| Result rendering | 100k-row tables virtualised at 60 fps | Storybook and unit tests in `web/src/viz` |

## Running the k6 scenarios

Scripts live in [`test/load`](../../test/load). The **Load test** workflow runs them every night and on demand (Actions, "Load test", choose the scenario and duration). It builds the image, starts PostgreSQL and Kpivia in Docker on the runner, and fails when a threshold is missed. The job summary shows the k6 results; the numbers on a shared runner are a regression signal, not a capacity statement.

To run locally against a test instance:

```sh
KPIVIA_AUTH_COOKIE_SECURE=false make dev            # or any test deployment on plain HTTP
k6 run -e ADMIN_PASSWORD='a-long-test-password' -e SOURCE_HOST=localhost \
  -e SOURCE_PASSWORD=... test/load/dashboard.js
```

Never run them against production. Sign-in is rate limited per client IP, so `api.js` and `dashboard.js` sign in once and share the session between virtual users; `login.js` runs at the limit's pace.

## Reading results

- `http_req_duration{scenario:metadata}` p95 is the API budget; compare per replica (multiply `RATE` by the replicas behind the load balancer).
- `dashboard_first_tile` and `dashboard_all_tiles` are custom trends: the fastest tile and the whole batch of 12 parallel tile queries.
- Check Prometheus metrics ([observability.md](observability.md)) and PostgreSQL's `pg_stat_statements` when a budget is missed. Typical causes: a too-small `KPIVIA_DATABASE_MAX_CONNS`, a cold or disabled result cache, or CPU limits that throttle the pod.

## Sizing hints

- One web replica with 250m CPU request comfortably serves the metadata budget; add replicas for query concurrency rather than raw request rate.
- Each pod keeps up to `KPIVIA_DATABASE_MAX_CONNS` connections; keep the total below PostgreSQL's `max_connections`.
- The in-memory result cache is per process (`KPIVIA_QUERY_CACHE_MEMORY_MB`); use the Parquet tier on a shared volume for larger working sets.
