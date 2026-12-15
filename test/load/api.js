// Metadata API: p95 < 150 ms at 200 requests/s (docs/architecture.md section 7).
// The target is per replica: scale RATE with the number of replicas.
//   k6 run -e ADMIN_PASSWORD=... [-e RATE=200] [-e DURATION=2m] test/load/api.js
import http from "k6/http";
import { check } from "k6";
import { BASE_URL, budgets, ensureAdmin, useSession } from "./lib.js";

const rate = Number(__ENV.RATE || 200);

export const options = {
  scenarios: {
    metadata: {
      executor: "constant-arrival-rate",
      rate,
      timeUnit: "1s",
      duration: __ENV.DURATION || "2m",
      preAllocatedVUs: 50,
      maxVUs: 400,
    },
  },
  thresholds: {
    "http_req_duration{scenario:metadata}": [`p(95)<${budgets.apiP95}`],
    http_req_failed: ["rate<0.001"],
    checks: ["rate>0.999"],
  },
};

export function setup() {
  // One shared session: sign-ins are rate limited and Argon2id is slow.
  return ensureAdmin();
}

export default function (data) {
  useSession(data);
  const res = http.batch([
    ["GET", `${BASE_URL}/api/v1/auth/session`, null, { tags: { name: "session" } }],
    ["GET", `${BASE_URL}/api/v1/datasources`, null, { tags: { name: "datasources" } }],
    ["GET", `${BASE_URL}/api/v1/query-history`, null, { tags: { name: "history" } }],
  ]);
  check(res[0], { "session 200": (r) => r.status === 200 });
  check(res[1], { "datasources 200": (r) => r.status === 200 });
  check(res[2], { "history 200": (r) => r.status === 200 });
}
