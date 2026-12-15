// Quick end-to-end check that the scenarios' assumptions still hold: sign in,
// call the metadata API, run a query. One virtual user, a few iterations.
//   k6 run -e ADMIN_PASSWORD=... test/load/smoke.js
import http from "k6/http";
import { check } from "k6";
import { BASE_URL, ensureAdmin, ensureSource, runQuery, useSession } from "./lib.js";

export const options = {
  vus: 1,
  iterations: 5,
  thresholds: {
    checks: ["rate==1"],
    http_req_failed: ["rate==0"],
  },
};

export function setup() {
  const session = ensureAdmin();
  return { ...session, source: ensureSource(session) };
}

export default function (data) {
  useSession(data);
  const health = http.get(`${BASE_URL}/readyz`, { tags: { name: "readyz" } });
  const q = runQuery(data.csrf, data.source, "SELECT 1 AS one", "query");
  check(health, { "ready": (r) => r.status === 200 });
  check(q, { "query 200": (r) => r.status === 200 });
}
