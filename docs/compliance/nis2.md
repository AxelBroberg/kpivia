# NIS2 Article 21(2) mapping

Directive (EU) 2022/2555 requires essential and important entities to take risk-management measures. This table maps the measures in Article 21(2)(a) to (j) to Kpivia. In Sweden the Directive is implemented by the Cybersecurity Act (*cybersäkerhetslagen*). Status key: see [README](README.md).

| Measure | Kpivia support | Status | Operator responsibility |
|---|---|---|---|
| (a) Risk analysis and information system security policies | Threat model and design in [security-compliance.md](../security-compliance.md); secure defaults | Implemented | Your risk assessment and policies |
| (b) Incident handling | Tamper-evident audit log and SIEM export (OTLP, syslog, webhook) for detection and forensics | Implemented | Incident process; the notification clock below |
| (c) Business continuity, backup, disaster recovery | Stateless server, all state in PostgreSQL; backup, restore and upgrade runbooks; HA via replicas and PDBs on Kubernetes | Implemented (docs) | Backups, DR tests, database HA |
| (d) Supply chain security | SBOM (CycloneDX), cosign signatures, SLSA provenance, pinned and scanned dependencies, minimum release age for updates | Implemented | Verify artefacts before deploying; supplier management |
| (e) Security in acquisition, development and maintenance, incl. vulnerability handling and disclosure | Secure SDLC, required CI security checks, [SECURITY.md](../../SECURITY.md) disclosure policy, advisories | Implemented | Patch management SLAs |
| (f) Policies to assess effectiveness of measures | Audit verification, `govulncheck`/OSV in CI; [ASVS self-assessment](asvs.md); external pen test planned | Partial (#68) | Internal audits |
| (g) Basic cyber hygiene and training | [hardening.md](hardening.md), secure defaults | Implemented | Staff training |
| (h) Cryptography and encryption | Envelope encryption of stored secrets, Argon2id, TLS for all connections (verify-full to PostgreSQL by default) | Implemented | Disk and backup encryption, TLS termination |
| (i) HR security, access control, asset management | Deny-by-default RBAC, groups, per-source data permissions, Auditor role; asset inventory via SBOM | Implemented | Joiner-mover-leaver process |
| (j) MFA, secured communications, secured emergency communication | Server-side sessions, lockout; MFA (TOTP, passkeys) and SSO planned | Partial (#12, #13) | Enforce MFA at the identity provider or reverse proxy until native MFA lands |

## Reporting timeline (Article 23)

Kpivia produces the evidence; you report. The Directive expects an early warning within 24 hours of becoming aware of a significant incident, an incident notification within 72 hours, and a final report within one month. Use the audit export and `kpivia audit verify` output as evidence of what was accessed and whether the log is intact.
