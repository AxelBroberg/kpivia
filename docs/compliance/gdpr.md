# GDPR mapping

Kpivia is run by the customer, who is the controller. The software has no telemetry or phone-home by default and introduces no sub-processors. Optional integrations you enable (SMTP, SSO, SIEM, Have I Been Pwned lookups, AI providers) are your processors or recipients and belong in your records. Status key: see [README](README.md).

| Article | Requirement | Kpivia support | Status |
|---|---|---|---|
| 5(1)(c) | Data minimisation | Stores only what the product needs; audit personal data is stored apart from the event (`audit_event_personal`); PII-flagged columns | Implemented |
| 5(1)(e) | Storage limitation | Audit retention (`KPIVIA_AUDIT_RETENTION_DAYS`, default 365, minimum 30), pseudonymisation after `KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS` (default 180), result-cache TTL and size limits, session timeouts | Implemented |
| 5(1)(f), 32 | Integrity and confidentiality | See [iso27001.md](iso27001.md) A.8.x rows: encryption, access control, audit chain | Implemented |
| 12 to 15, 20 | Access and portability | Per-user data export | Planned |
| 17 | Erasure | User disabling (ends sessions) and removal; audit entries are pseudonymised, not deleted, to keep the chain verifiable (legal obligation / legitimate interest to be recorded by the controller) | Partial |
| 25 | Data protection by design and default | Secure defaults (telemetry off, public links off, cookies `Secure`), PII flags in the catalogue, masking policies | Implemented |
| 28 | Processor contracts | None needed for Kpivia itself; applies to hosting and optional integrations | Operator |
| 30 | Records of processing | [ropa-template.md](ropa-template.md) lists what Kpivia stores | Implemented (template) |
| 32 | Security of processing | [hardening.md](hardening.md) and this pack | Implemented |
| 33, 34 | Breach notification | Audit log, SIEM export and verification support detection and scoping; 72-hour notification is yours | Operator |
| 35 | DPIA | [dpia-template.md](dpia-template.md) | Implemented (template) |
| 44 to 49 | International transfers | Self-hosted; no transfers unless you choose a hosting region or integration outside the EEA | Operator |

## Personal data Kpivia stores

| Data | Where | Retention |
|---|---|---|
| Name, email, password hash, role and group membership, user attributes | `users` and related tables | Until the account is deleted |
| Sessions (opaque ID hash, IP, user agent) | `sessions` | Until expiry or sign-out |
| Audit events: actor display name, email, client IP, user agent | `audit_event_personal` | Pseudonymised after the configured period, deleted with the event after retention |
| Query history (SQL text, user, time) | `query_history` | Per instance policy |
| Cached query results (may contain source personal data) | memory and optional Parquet tier | `KPIVIA_QUERY_CACHE_TTL` |
| Uploaded files | `KPIVIA_DATA_DIR` | Until deleted |

Personal data inside your data sources is not copied except transiently in the result cache and exports.
