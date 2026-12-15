// Sign-in under load. Argon2id is deliberately expensive, so this measures
// capacity, not speed records. Sign-in is rate limited per client IP (see
// docs/operations/authentication.md): the default of 20 per minute per address
// (burst 10) caps one load generator at about one sign-in every 3 seconds, so
// the default here is one every 5 seconds. Use several source addresses to
// measure more.
//   k6 run -e ADMIN_PASSWORD=... [-e RATE=1 -e TIME_UNIT=5s] test/load/login.js
import http from "k6/http";
import { check } from "k6";
import { BASE_URL, ADMIN_EMAIL, ADMIN_PASSWORD, ensureAdmin } from "./lib.js";

export const options = {
  scenarios: {
    login: {
      executor: "constant-arrival-rate",
      rate: Number(__ENV.RATE || 1),
      timeUnit: __ENV.TIME_UNIT || "5s",
      duration: __ENV.DURATION || "1m",
      preAllocatedVUs: 10,
      maxVUs: 50,
    },
  },
  thresholds: {
    "http_req_duration{name:login}": ["p(95)<1500"],
    "checks": ["rate>0.99"],
  },
};

export function setup() {
  ensureAdmin();
}

export default function () {
  const res = http.post(
    `${BASE_URL}/api/v1/auth/login`,
    JSON.stringify({ email: ADMIN_EMAIL, password: ADMIN_PASSWORD }),
    { headers: { "Content-Type": "application/json" }, tags: { name: "login" } },
  );
  check(res, { "login 200": (r) => r.status === 200 });
  if (res.status === 200) {
    http.post(`${BASE_URL}/api/v1/auth/logout`, null, {
      headers: { "X-CSRF-Token": res.json("csrfToken") },
      tags: { name: "logout" },
    });
  }
}
