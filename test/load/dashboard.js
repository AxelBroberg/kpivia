// A dashboard opening: 12 tile queries issued in parallel, warm cache
// (first tile < 1 s, all tiles < 2 s; docs/architecture.md section 7).
//   k6 run -e ADMIN_PASSWORD=... [-e VUS=20] [-e DURATION=2m] test/load/dashboard.js
import http from "k6/http";
import { check } from "k6";
import { Trend } from "k6/metrics";
import { BASE_URL, budgets, authHeaders, ensureAdmin, ensureSource, useSession } from "./lib.js";

const firstTile = new Trend("dashboard_first_tile", true);
const allTiles = new Trend("dashboard_all_tiles", true);

export const options = {
  scenarios: {
    dashboard: {
      executor: "constant-vus",
      vus: Number(__ENV.VUS || 20),
      duration: __ENV.DURATION || "2m",
    },
  },
  thresholds: {
    dashboard_first_tile: [`p(95)<${budgets.dashboardFirstTile}`],
    dashboard_all_tiles: [`p(95)<${budgets.dashboardAllTiles}`],
    http_req_failed: ["rate<0.001"],
    checks: ["rate>0.999"],
  },
};

// Twelve distinct, cheap, cacheable aggregations (the dashboard tiles).
const tiles = Array.from({ length: 12 }, (_, i) =>
  `SELECT ${i} AS tile, count(*) AS n FROM generate_series(1, ${(i + 1) * 1000}) AS g`,
);

export function setup() {
  const session = ensureAdmin();
  const csrf = session.csrf;
  const source = ensureSource(session);
  // Warm the result cache so the scenario measures the warm path.
  for (const sql of tiles) {
    http.post(`${BASE_URL}/api/v1/queries`, JSON.stringify({ dataSourceId: source, sql }), authHeaders(csrf));
  }
  return { ...session, source };
}

export default function (data) {
  useSession(data);
  const start = Date.now();
  const reqs = tiles.map((sql) => [
    "POST",
    `${BASE_URL}/api/v1/queries`,
    JSON.stringify({ dataSourceId: data.source, sql }),
    { ...authHeaders(data.csrf), tags: { name: "tile" } },
  ]);
  const res = http.batch(reqs);
  allTiles.add(Date.now() - start);
  firstTile.add(Math.min(...res.map((r) => r.timings.duration)));
  for (const r of res) check(r, { "tile 200": (x) => x.status === 200 });
}
