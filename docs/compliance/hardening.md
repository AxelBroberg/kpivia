# Operator hardening guide

Kpivia ships secure defaults (cookies `Secure`, strict CSP, deny-by-default authorisation, no telemetry, public links off). This guide lists what you must still do, ordered by impact. For Kubernetes see also [../operations/kubernetes.md](../operations/kubernetes.md).

## 1. Network and TLS

- Terminate TLS 1.2+ (prefer 1.3) in front of Kpivia (reverse proxy, ingress or load balancer), or set `KPIVIA_TLS_CERT_FILE` and `KPIVIA_TLS_KEY_FILE`. Never expose plain HTTP: `KPIVIA_AUTH_COOKIE_SECURE=false` is for local development only.
- Set `KPIVIA_PUBLIC_URL` to the external `https://` address (used in emailed links, OIDC and passkeys).
- Set `KPIVIA_HTTP_TRUSTED_PROXIES` to your proxy CIDRs so audit logs and rate limits see real client IPs. Leave it unset if clients connect directly, otherwise `X-Forwarded-For` could be forged.
- Send `Strict-Transport-Security` from your TLS-terminating proxy once every client reaches Kpivia over HTTPS.
- Leave `KPIVIA_EMBED_FRAME_ANCESTORS` unset unless you embed Kpivia in Microsoft 365; then list your own tenant's origins, not wildcards (see [Microsoft 365 embedding](../operations/microsoft-365.md)). Do not let the proxy override the `Content-Security-Policy` or `X-Frame-Options` of Kpivia's responses.
- Do not expose the metrics port (`KPIVIA_METRICS_ADDR`) publicly; scrape it from the internal network.
- Keep PostgreSQL on a private network and require TLS: Kpivia defaults to `sslmode=verify-full`; only override it for a local socket or isolated network.

## 2. Database

- Run PostgreSQL 18 with `scram-sha-256`, data checksums, and encrypted volumes and backups.
- Use two roles: a migration role (`KPIVIA_DATABASE_MIGRATE_URL`) that owns the schema, and a runtime role without DDL rights. Migrations revoke `UPDATE`/`DELETE` on the audit table from every role but the migration role, so a compromised application cannot rewrite history ([audit.md](../operations/audit.md), [database.md](../operations/database.md#roles-least-privilege)).
- Size `KPIVIA_DATABASE_MAX_CONNS` times replicas below `max_connections`.
- Restrict network access to PostgreSQL to Kpivia pods or hosts.

## 3. Secrets and keys

- Generate the keyring with `kpivia keys generate`; store it in a secret manager or an orchestrator Secret, mounted read-only and readable only by the service user. Back it up **separately** from the database; without it stored data source credentials are unrecoverable ([encryption.md](../operations/encryption.md)).
- Rotate the key encryption key on a schedule and after any suspected exposure (`kpivia keys rotate`).
- Provide SMTP and webhook secrets through `*_FILE` variables or Secrets, never in images or Git. Kpivia never logs secrets.
- Create data source accounts with **read-only** database permissions limited to the schemas Kpivia should query.

## 4. Authentication and access

- Complete the first-run setup immediately after deployment; restrict reachability until then.
- Keep the default password policy (12+ characters, breached-password check). Enable the offline list (`KPIVIA_AUTH_BREACHED_PASSWORDS_FILE`) for air-gapped installs. `KPIVIA_AUTH_HIBP` sends a 5-character hash prefix to an external service; enable it only if that is acceptable.
- Keep session timeouts short (`KPIVIA_AUTH_SESSION_IDLE_TIMEOUT`, `KPIVIA_AUTH_SESSION_MAX_AGE`).
- Give people the least role they need (Viewer, Analyst, Editor), keep the Admin group small, use the Auditor role for reviewers, and review grants regularly ([permissions.md](../operations/permissions.md)).
- Prefer SSO and MFA as they become available (roadmap #12, #13).

## 5. Data access

- Use data permissions per source, and row- and column-level policies for sensitive data ([semantic/policies.md](../semantic/policies.md)). Flag PII columns during schema sync so they are masked or hidden by default.
- Restrict where data sources may connect with `KPIVIA_DATASOURCE_EGRESS_ALLOW` / `_DENY`. Link-local and cloud metadata addresses are always denied (SSRF protection, `internal/datasource/netguard`).
- Keep raw SQL (`query.sql`) for trusted roles only.
- Leave `KPIVIA_QUERY_CACHE_*` at defaults or lower; results are cached per compiled statement, which already includes the data policies applied, and cache directories should sit on encrypted storage.

## 6. Logging, monitoring and audit

- Export audit events to your SIEM (webhook with HMAC, TLS syslog or OTLP) and alert on repeated failed sign-ins, permission changes and mass exports ([audit.md](../operations/audit.md)).
- Run `kpivia audit verify` on a schedule (for example a daily CronJob) and alert on failure.
- Choose `KPIVIA_AUDIT_RETENTION_DAYS` and `KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS` to match your retention policy; set `KPIVIA_AUDIT_EXPORT_PERSONAL=false` if your SIEM must not receive personal data.
- Keep application logs at `info` in JSON format and ship them with your platform logger. Telemetry exports nothing unless you configure OTLP.
- Synchronise host clocks (NTP); audit timestamps are UTC from the host.

## 7. Runtime and supply chain

- Run the official image (distroless, non-root uid 65532, read-only root filesystem, all capabilities dropped, `no-new-privileges`). The Compose file and Helm chart already do this; do not weaken it.
- Pin by tag or digest and verify the cosign signature, SBOM and provenance before deploying ([install.md](../operations/install.md#verifying-a-release)).
- Subscribe to GitHub security advisories for the repository and upgrade promptly. Before 1.0 only the latest release is supported ([supply-chain.md](supply-chain.md)).
- Scan the image in your registry and keep the host and Kubernetes patched.

## 8. Backup and recovery

- Back up PostgreSQL (with point-in-time recovery where possible) and the keyring separately, encrypt both, and test a restore at least twice a year.
- Document the restore runbook and the contact path for security incidents; see [nis2.md](nis2.md) for notification timelines.

## Recommended settings for regulated environments

| Setting                                         | Value                                                |
| ----------------------------------------------- | ---------------------------------------------------- |
| `KPIVIA_AUTH_COOKIE_SECURE`                     | `true` (default)                                     |
| `KPIVIA_AUTH_SESSION_IDLE_TIMEOUT` / `_MAX_AGE` | `15m` / `8h`                                         |
| `KPIVIA_AUTH_LOCKOUT_THRESHOLD`                 | `5` (default) or lower                               |
| `KPIVIA_DATABASE_SSLMODE`                       | `verify-full` (default)                              |
| `KPIVIA_AUDIT_RETENTION_DAYS`                   | per your policy; at least 365 for ISO 27001 evidence |
| `KPIVIA_AUDIT_EXPORT_*`                         | at least one SIEM sink configured                    |
| `KPIVIA_DATASOURCE_EGRESS_ALLOW`                | exact CIDRs of your databases                        |
| `KPIVIA_QUERY_CACHE_TTL`                        | short for highly sensitive data, `0` to disable      |
