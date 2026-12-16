# Kpivia security and compliance design

Kpivia is software that organisations run themselves. Kpivia cannot make an organisation compliant on its own, but it must (1) be secure by default, (2) give operators the controls and evidence they need for **ISO/IEC 27001:2022**, **NIS2** (Directive (EU) 2022/2555, in Sweden the Cybersecurity Act / _cybersäkerhetslagen_), **GDPR**, and (3) meet the product obligations of the **EU Cyber Resilience Act (CRA)** for products with digital elements.

## 1. Principles

1. **Secure by default.** Public links, raw SQL for non-admins, AI features, exports above a row cap and telemetry are all off until an administrator enables them.
2. **Least privilege.** Deny by default; every API handler declares the permission it needs and a test asserts it.
3. **Defence in depth.** App-level authorisation plus Postgres row-level security for tenant isolation; read-only source credentials; network-isolated renderer.
4. **Everything important is audited.** Tamper-evident, exportable audit trail.
5. **Privacy by design (GDPR Art. 25).** Data minimisation, no phone-home, configurable retention, PII-aware semantic layer.
6. **Transparent supply chain.** SBOM, signed artefacts, provenance, public vulnerability handling.

## 2. Threat model (summary)

STRIDE is applied per component and kept in `docs/threat-model.md` (living document, reviewed each phase). Top risks and primary mitigations:

| Threat                                                                                  | Mitigation                                                                                                                                                                                                                                                                                                        |
| --------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Account takeover                                                                        | Argon2id passwords, breached-password check (k-anonymity, offline list option), MFA (TOTP, WebAuthn/passkeys), SSO enforcement, login rate limiting, session binding and rotation                                                                                                                                 |
| Broken access control / IDOR                                                            | Central `authz` policy evaluation, resource-level checks in the service layer (not only handlers), automated permission tests per endpoint                                                                                                                                                                        |
| SQL injection via query builder or parameters                                           | Semantic compiler emits parameterised SQL; identifiers quoted via dialect; raw SQL limited to permitted roles and sources; parameters bound, never interpolated                                                                                                                                                   |
| Data exfiltration                                                                       | Row/column policies, export permissions and row caps, watermarking, audit of every query and export, egress-restricted renderer                                                                                                                                                                                   |
| Credential theft (data source secrets)                                                  | Envelope encryption, never returned by API, optional external secret stores (Vault, cloud KMS), rotation                                                                                                                                                                                                          |
| XSS in dashboards (markdown, custom HTML)                                               | Sanitised markdown (no raw HTML by default), strict CSP with nonces, Trusted Types                                                                                                                                                                                                                                |
| SSRF via connectors/webhooks                                                            | Allow/deny lists for destination hosts, block link-local/metadata IPs by default, egress policy docs                                                                                                                                                                                                              |
| Supply chain compromise                                                                 | Pinned and reviewed dependencies, Renovate, `govulncheck`/OSV scanning, signed releases, SLSA provenance, reproducible builds                                                                                                                                                                                     |
| Malicious uploaded files (zip bombs, oversized files, path tricks, file reads from SQL) | Size cap enforced while streaming, xlsx decompression limit, server-chosen file names inside the source folder, loads run in a DuckDB sandbox (allowed directories limited to the staging folder, external access off, configuration locked), uploads sources queried read-only                                   |
| Second copy of source data in extracts (disclosure, stale personal data, erasure)       | Per-generation encryption with cryptographic erasure, policies enforced by the compiler at query time (extracts store unfiltered rows), columns denied to everyone never extracted, idle and absolute retention, erasure hook, admin purge, `servedFrom` in the audit log; see [threat-model.md](threat-model.md) |
| Tampering with audit logs                                                               | Hash-chained append-only table, DB role without UPDATE/DELETE, periodic anchoring and SIEM export                                                                                                                                                                                                                 |

## 3. Identity and access

- **Local accounts**: Argon2id (OWASP parameters), password policy aligned with NIST SP 800-63B (length over complexity, breached-password check), lockout with exponential backoff.
- **MFA**: TOTP and WebAuthn/passkeys; admins can require MFA for all or for privileged roles.
- **SSO**: OpenID Connect (Entra ID, Google, Okta, Keycloak, Authentik), SAML 2.0, with JIT provisioning and group → role mapping. **SCIM 2.0** for automated provisioning/deprovisioning (ISO A.5.18).
- **Sessions**: server-side, opaque IDs in `HttpOnly; Secure; SameSite=Lax` cookies, CSRF tokens, idle and absolute timeouts, re-authentication for sensitive actions, "sign out everywhere".
- **API tokens**: scoped, expiring, stored hashed, shown once, attributable to a user or service account.
- **Privilege boundaries**: delegated managers cannot escalate. Acting on an account or service account that holds privileged permissions (`users.manage`, `groups.manage`, `roles.manage`, `settings.manage`, `tokens.manage`) needs every permission that account holds, or Admin: this covers password-reset links, MFA reset, disabling, session revocation, service-account tokens, adding members to groups that carry privileged roles and assigning privileged roles (`403 insufficient_privilege`, audited as `authz.deny`). The last active administrator cannot be disabled, removed or demoted.
- **Authorisation model**: RBAC (built-in roles: Viewer, Analyst, Editor, Admin, Auditor + custom roles) combined with resource permissions on collections and data permissions on sources/schemas/tables. Row-level and column-level policies via user attributes. Separation of duties: the Auditor role can read audit logs but not change content or permissions.

## 4. Cryptography

| Data                                                            | Protection                                                                                                                                                                                                                                     |
| --------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| In transit                                                      | TLS 1.3 preferred (1.2 minimum) for browser, API and data source connections; HSTS; optional mTLS between components                                                                                                                           |
| Data source credentials, OIDC secrets, SMTP passwords, webhooks | AES-256-GCM envelope encryption: per-record data keys wrapped by a key-encryption key (KEK) from a file/env, HashiCorp Vault Transit, AWS KMS, Azure Key Vault or GCP KMS. Key IDs stored with ciphertext to support rotation without downtime |
| Passwords                                                       | Argon2id                                                                                                                                                                                                                                       |
| API tokens, recovery codes                                      | SHA-256 of high-entropy tokens (constant-time compare)                                                                                                                                                                                         |
| Embed tokens                                                    | Signed JWT (EdDSA/Ed25519) with short expiry                                                                                                                                                                                                   |
| At rest (Postgres, cache, exports)                              | Operator responsibility (disk/volume encryption); documented in the hardening guide; Kpivia encrypts sensitive fields itself regardless                                                                                                        |

Only standard library / vetted primitives are used; no custom crypto. A FIPS-compatible build (Go FIPS 140-3 module) is a later option.

## 5. Audit logging and monitoring

- **What**: authentication events (success/failure, MFA, SSO), session events, user/group/role/permission changes, data source changes, content create/update/delete/share, every query execution (user, source, query fingerprint and optionally full SQL, rows, duration, outcome), exports and downloads, public link and embed usage, admin/settings changes, AI assistant prompts.
- **Format**: structured events with actor, action, target, outcome, timestamp (UTC, NTP-synced host assumed), source IP, user agent, request ID, trace ID.
- **Integrity**: append-only table, each row stores `hash = SHA-256(prev_hash || canonical_event)`; `kpivia audit verify` checks the chain; database role used by the app has no UPDATE/DELETE on the table.
- **Export**: OTLP logs, syslog (RFC 5424), webhook and JSONL download for SIEM integration (ISO A.8.15/A.8.16, NIS2 incident detection).
- **Retention**: configurable (default 365 days), with pseudonymisation of personal data after a configurable period.
- **Operational telemetry**: OpenTelemetry traces/metrics, health and readiness endpoints, security-relevant alerts (brute force, mass export, privilege escalation).

## 6. GDPR

Kpivia is typically run by the customer, who is the **controller**; Kpivia itself processes no data on behalf of anyone, has **no telemetry or phone-home by default** and therefore introduces **no sub-processors**. This makes DPAs simple. Built-in support:

| Requirement                                            | Feature                                                                                                                                                                                                                                                                                                                                                      |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Art. 5 minimisation & storage limitation               | Retention policies for query result cache, extracts (idle and absolute limits), exports, audit logs, sessions, deleted content; PII-tagged columns can be masked or hidden by default                                                                                                                                                                        |
| Art. 15/20 access & portability                        | Admin export of all data held about a user (profile, content, audit entries) as JSON                                                                                                                                                                                                                                                                         |
| Art. 17 erasure                                        | User deletion with content reassignment; audit entries are pseudonymised (not deleted) to preserve integrity, documented as legitimate interest / legal obligation. Erasure at the source propagates to extracts: affected extracts stop serving, are rebuilt and their old generations are destroyed with their keys (runbook in `docs/compliance/gdpr.md`) |
| Art. 17 erasure in input tables (write-back)           | Columns flagged personal are removed from rows and history on request (`POST /api/v1/input-tables/{id}/erasure`); history entries stay as pseudonymised evidence, audit events never hold values, per-table history retention; see ADR-0021                                                                                                                  |
| Approval trail of data apps                            | Requests and their append-only trail hold user ids, the action and a bounded free-text comment, never row values; they are evidence and are not erased on request (Art. 17(3)(e)); webhooks send ids only; see ADR-0024                                                                                                                                      |
| Art. 25 privacy by design                              | Secure defaults listed in §1, PII detection during schema sync, column masking                                                                                                                                                                                                                                                                               |
| Art. 21 objection and Art. 7(3) withdrawal for digests | Every metric digest carries sign-in-free unsubscribe and frequency controls (ADR-0017); automatic insights never analyse dimensions flagged as personal data and are built per recipient with their own row and column policies                                                                                                                              |
| Art. 30 records of processing                          | Template in `docs/compliance/ropa-template.md` and an admin page listing the personal data Kpivia stores                                                                                                                                                                                                                                                     |
| Art. 32 security of processing                         | Everything in this document                                                                                                                                                                                                                                                                                                                                  |
| Art. 33/34 breach notification                         | Audit trail and alerts support detection and investigation; incident runbook template                                                                                                                                                                                                                                                                        |
| Art. 35 DPIA                                           | DPIA template for operators who model special-category data                                                                                                                                                                                                                                                                                                  |
| International transfers                                | Self-hosted; optional AI providers are opt-in with a clear warning and support for self-hosted models                                                                                                                                                                                                                                                        |

## 7. ISO/IEC 27001:2022 Annex A mapping (product-supported controls)

| Control                                      | Kpivia support                                                                    |
| -------------------------------------------- | --------------------------------------------------------------------------------- |
| A.5.15 Access control, A.5.18 Access rights  | RBAC, data permissions, SCIM deprovisioning, access reviews report                |
| A.5.17 Authentication information            | Argon2id, token hashing, secret encryption                                        |
| A.5.33 Protection of records, A.8.15 Logging | Hash-chained audit log, retention                                                 |
| A.5.34 Privacy and PII protection            | GDPR features above                                                               |
| A.8.2 Privileged access rights               | Admin role separation, re-auth for sensitive actions, Auditor role                |
| A.8.3 Information access restriction         | Row/column-level policies (also on queries served from extracts), export controls |
| A.8.5 Secure authentication                  | MFA, SSO, session security                                                        |
| A.8.9 Configuration management               | Config as code, documented hardened defaults, `kpivia doctor` config checks       |
| A.8.12 Data leakage prevention               | Export caps, watermarking, public links off by default, audit alerts              |
| A.8.13 Information backup                    | Backup/restore docs and `kpivia backup` for metadata                              |
| A.8.16 Monitoring activities                 | OTLP/syslog export, security alerts                                               |
| A.8.20–8.22 Network security                 | TLS, SSRF protections, network segmentation guidance                              |
| A.8.10 Information deletion                  | Retention limits, cryptographic erasure of extracts, erasure hook, admin purge    |
| A.8.24 Use of cryptography                   | §4 and key rotation; per-generation extract keys                                  |
| A.8.25–8.29 Secure development & testing     | §9 secure SDLC                                                                    |
| A.8.8 Technical vulnerability management     | Vulnerability disclosure policy, security advisories, patch releases              |
| A.8.32 Change management                     | PR workflow, signed releases, changelogs                                          |

## 8. NIS2 and the Cyber Resilience Act

NIS2 Article 21 requires essential and important entities to manage risks including **supply chain security**, **secure development and vulnerability handling**, **MFA**, **cryptography**, **access control** and **incident handling**. Kpivia supports operators by providing MFA/SSO, encryption, audit logs and SIEM integration, plus supplier transparency: SBOM, signed images, a security policy and advisories.

The CRA (Regulation (EU) 2024/2847) adds product obligations: vulnerability reporting from September 2026 and full essential requirements from December 2027. Kpivia's design targets them from the start: secure-by-default configuration, SBOM (CycloneDX) per release, coordinated vulnerability disclosure (`SECURITY.md`), security updates separable from feature updates, documented support periods.

## 9. Secure SDLC

- Branch protection on `main`: PR required, CI must pass, linear history, signed commits encouraged.
- CI gates: `golangci-lint` (incl. `gosec`), `govulncheck`, ESLint/TypeScript strict, unit + integration tests, **CodeQL**, **OSV-Scanner**, **gitleaks** secret scanning, **Trivy** image scan, license check (no copyleft surprises in dependencies), OpenAPI lint.
- Release: reproducible builds, **distroless non-root images** with read-only root filesystem, **Syft** CycloneDX SBOM, **cosign** keyless signatures, **SLSA** build provenance attestation, release-please changelog.
- Dependency updates via Renovate (grouped, with minimum release age to reduce typosquat/compromise risk).
- Security tests: authorisation matrix tests, fuzzing for the SQL compiler and parsers (Go native fuzzing), DAST (OWASP ZAP baseline) against a running instance in CI, periodic external pen test before 1.0.
  - Fuzzing: `scripts/fuzz.sh` (`make fuzz`) runs every `Fuzz*` target; the **Fuzz** workflow runs each for 20 s on Go pull requests and for minutes weekly. A crashing input is committed under `testdata/fuzz/` as a regression test.
  - DAST: the **DAST** workflow builds the image, starts the Compose stack and runs the ZAP baseline scan (`.zap/rules.tsv` fails the build when secure-default headers or cookie flags regress) on relevant PRs, `main` and weekly; the report is an artefact. Authenticated scans and the external pen test are tracked in #68.
- Threat model updated each phase; security review checklist in the PR template.

## 10. Hardening guide (operator)

Delivered in [`docs/compliance/hardening.md`](compliance/hardening.md), with control mappings in [`docs/compliance/`](compliance/README.md): TLS termination options, reverse proxy headers, disk encryption, Postgres least-privilege roles, KEK storage, backup encryption, network policies (Helm), log export, recommended settings for ISO/NIS2 environments.
