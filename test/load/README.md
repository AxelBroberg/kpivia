# Load tests

[k6](https://k6.io) scenarios that check the performance budgets in [docs/architecture.md](../../docs/architecture.md#7-performance-targets). See [docs/operations/performance.md](../../docs/operations/performance.md) for how to run and read them.

| Script | Scenario | Budget (threshold) |
|---|---|---|
| `smoke.js` | one user: readiness, sign-in, query | all checks pass |
| `api.js` | metadata API at 200 req/s | p95 < 150 ms |
| `dashboard.js` | opening a dashboard: 12 parallel cached queries | first tile p95 < 1 s, all tiles p95 < 2 s |
| `login.js` | sign-in capacity (Argon2id) | p95 < 1.5 s |

```sh
# Test instance on plain HTTP: cookies must not be Secure.
export KPIVIA_AUTH_COOKIE_SECURE=false
k6 run -e BASE_URL=http://127.0.0.1:8080 -e ADMIN_PASSWORD='a-long-test-password' \
  -e SOURCE_HOST=db -e SOURCE_PASSWORD=... test/load/smoke.js
```

Never point these at production: the scripts create an administrator through first-run setup when the instance is empty, and a data source named "k6 load test".
