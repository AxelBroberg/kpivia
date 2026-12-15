// Shared helpers for the Kpivia k6 scenarios. Configuration comes from
// environment variables (k6 -e NAME=value):
//
//   BASE_URL        server address (default http://127.0.0.1:8080)
//   ADMIN_EMAIL     administrator used by the scenarios (default load@example.com)
//   ADMIN_PASSWORD  its password (required; created through first-run setup when
//                   the instance has no users)
//   SOURCE_HOST/SOURCE_PORT/SOURCE_DB/SOURCE_USER/SOURCE_PASSWORD
//                   PostgreSQL data source the query scenarios run against
//                   (created on first use; default: the host's postgres:5432)
import http from "k6/http";
import { check, fail } from "k6";

export const BASE_URL = __ENV.BASE_URL || "http://127.0.0.1:8080";
export const ADMIN_EMAIL = __ENV.ADMIN_EMAIL || "load@example.com";
export const ADMIN_PASSWORD = __ENV.ADMIN_PASSWORD || fail("set ADMIN_PASSWORD (-e ADMIN_PASSWORD=...)");

const json = { headers: { "Content-Type": "application/json" } };

// Performance budgets from docs/architecture.md section 7.
export const budgets = {
  apiP95: 150, // ms, metadata API at 200 req/s per replica
  dashboardFirstTile: 1000, // ms, warm cache, 12 tiles
  dashboardAllTiles: 2000, // ms
};

// signIn logs in and returns the session ({csrf, cookies}); the cookie also
// lives in the calling VU's cookie jar.
export function signIn(email = ADMIN_EMAIL, password = ADMIN_PASSWORD) {
  const res = http.post(`${BASE_URL}/api/v1/auth/login`, JSON.stringify({ email, password }), {
    ...json,
    tags: { name: "login" },
  });
  if (!check(res, { "login 200": (r) => r.status === 200 })) {
    fail(`login failed: ${res.status} ${res.body}`);
  }
  return shareSession(res);
}

// ensureAdmin creates the administrator when the instance is new, otherwise
// signs in, and returns the session ({csrf, cookies}).
export function ensureAdmin() {
  const status = http.get(`${BASE_URL}/api/v1/auth/setup`, { tags: { name: "setup_status" } });
  if (status.status === 200 && status.json("required") === true) {
    const res = http.post(
      `${BASE_URL}/api/v1/auth/setup`,
      JSON.stringify({ email: ADMIN_EMAIL, displayName: "Load test", password: ADMIN_PASSWORD }),
      { ...json, tags: { name: "setup" } },
    );
    if (res.status !== 201) fail(`setup failed: ${res.status} ${res.body}`);
    return shareSession(res);
  }
  return signIn();
}

// shareSession returns what setup() should hand to the VUs so that thousands
// of requests reuse one sign-in (sign-in is rate limited and Argon2id is slow).
export function shareSession(res) {
  const cookies = {};
  for (const [name, list] of Object.entries(res.cookies)) cookies[name] = list[0].value;
  return { csrf: res.json("csrfToken"), cookies };
}

// useSession installs a shared session into this VU's cookie jar.
export function useSession(data) {
  const jar = http.cookieJar();
  for (const [name, value] of Object.entries(data.cookies)) jar.set(BASE_URL, name, value);
}

export function authHeaders(csrf) {
  return { headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf } };
}

// ensureSource returns the ID of the load-test PostgreSQL data source, creating
// it when missing.
export function ensureSource(session) {
  const csrf = session.csrf;
  const list = http.get(`${BASE_URL}/api/v1/datasources`, { tags: { name: "list_sources" } });
  if (list.status !== 200) fail(`list data sources: ${list.status}`);
  const items = list.json("items") || list.json() || [];
  const found = (Array.isArray(items) ? items : []).find((s) => s.name === "k6 load test");
  if (found) return found.id;
  const body = {
    name: "k6 load test",
    kind: "postgres",
    host: __ENV.SOURCE_HOST || "postgres",
    port: Number(__ENV.SOURCE_PORT || 5432),
    database: __ENV.SOURCE_DB || "kpivia",
    username: __ENV.SOURCE_USER || "kpivia",
    password: __ENV.SOURCE_PASSWORD || "",
    tlsMode: __ENV.SOURCE_TLS_MODE || "disable",
  };
  const res = http.post(`${BASE_URL}/api/v1/datasources`, JSON.stringify(body), authHeaders(csrf));
  if (res.status !== 201) fail(`create data source: ${res.status} ${res.body}`);
  return res.json("id");
}

// runQuery executes one SQL statement and returns the response.
export function runQuery(csrf, dataSourceId, sql, name) {
  return http.post(
    `${BASE_URL}/api/v1/queries`,
    JSON.stringify({ dataSourceId, sql }),
    { ...authHeaders(csrf), tags: { name } },
  );
}
