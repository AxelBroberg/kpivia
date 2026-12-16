# GDPR mapping

Kpivia is run by the customer, who is the controller. The software has no telemetry or phone-home by default and introduces no sub-processors. Optional integrations you enable (SMTP, SSO, SIEM, Have I Been Pwned lookups, AI providers) are your processors or recipients and belong in your records. Status key: see [README](README.md).

| Article | Requirement | Kpivia support | Status |
|---|---|---|---|
| 5(1)(c) | Data minimisation | Stores only what the product needs; audit personal data is stored apart from the event (`audit_event_personal`); PII-flagged columns | Implemented |
| 5(1)(e) | Storage limitation | Extract retention (idle days per extract, `KPIVIA_EXTRACTS_MAX_AGE`), audit retention (`KPIVIA_AUDIT_RETENTION_DAYS`, default 365, minimum 30), pseudonymisation after `KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS` (default 180), result-cache TTL and size limits, session timeouts | Implemented |
| 5(1)(f), 32 | Integrity and confidentiality | See [iso27001.md](iso27001.md) A.8.x rows: encryption, access control, audit chain | Implemented |
| 12 to 15, 20 | Access and portability | Per-user data export | Planned |
| 17 | Erasure | Erasure at the source reaches extracts through the erasure hook (runbook below); user disabling (ends sessions) and removal; audit entries are pseudonymised, not deleted, to keep the chain verifiable (legal obligation / legitimate interest to be recorded by the controller) | Partial |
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
| Extracts: encrypted copies of source tables or models, which may hold personal data | `KPIVIA_EXTRACTS_DIR` (keys in `extract_generations`) | Replaced at each refresh; destroyed with the key after the grace period, on erasure, after the idle limit or the absolute limit, and on purge or delete |

Personal data inside your data sources is not copied except in the result cache, in exports and in extracts (only where an administrator created one).

## Runbook: erasing a data subject when extracts exist

1. Erase the data subject at the source as usual.
2. Propagate the erasure to the extracts of that source. Call the erasure hook with manage rights on the data source:

   ```
   POST /api/v1/extracts/erase
   {"dataSourceId": "<id>", "schema": "public", "table": "customers"}
   ```

   Leave `schema` and `table` out to cover every extract of the data source. Extracts of semantic models are always included. The GDPR toolkit (#57) calls the same hook (`extract.Service.Erase`).
3. From that moment the affected extracts do not serve (queries run on the source) and a full refresh is queued. When it has replaced the data, the previous generations are destroyed at once: the key first, then the file. The audit log shows `extract.erase.request` and `extract.erase.complete` for each extract. A refresh that fails keeps the extract out of service until a later one succeeds.
4. To remove everything immediately without waiting for a refresh, use `POST /api/v1/extracts/{extractId}/purge`: it destroys all generations and pauses the extract. Resume it to build a new copy.
5. **Backups.** Encrypted files in a volume snapshot are unreadable once the key is gone, which is why PostgreSQL (holding the wrapped keys) and the extracts volume must be restored together; after any restore, run step 2 again for erasures that happened after the backup. In `volume` encryption mode the files are not encrypted by Kpivia, so snapshots keep the data until they expire.
6. Record the request, the date and the audit event ids with your other erasure records.
