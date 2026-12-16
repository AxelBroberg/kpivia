# Record of processing activities (Article 30): template

Copy this file into your own records and fill in the fields. Kpivia-specific entries are pre-filled; add one row set per purpose for which you analyse personal data in Kpivia.

## Controller

| Field                               | Value |
| ----------------------------------- | ----- |
| Organisation                        |       |
| Contact / DPO                       |       |
| Representative (if outside the EEA) |       |

## Processing activity: operating the Kpivia platform

| Field                   | Value                                                                                                                                               |
| ----------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| Purpose                 | Provide business intelligence to employees and authorised partners                                                                                  |
| Legal basis             | Art. 6(1)(f) legitimate interest, or 6(1)(b)/(c) as applicable                                                                                      |
| Data subjects           | Users (staff, contractors)                                                                                                                          |
| Categories of data      | Name, email, role and group, user attributes, password hash, session data (IP, user agent), audit events, query history                             |
| Recipients              | Hosting provider; SIEM; SMTP provider; identity provider (if enabled)                                                                               |
| Third-country transfers | None by default; list any                                                                                                                           |
| Retention               | Audit: `KPIVIA_AUDIT_RETENTION_DAYS` (pseudonymised after `KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS`); sessions: until expiry; accounts: until deletion |
| Security measures       | See [hardening.md](hardening.md) and [gdpr.md](gdpr.md)                                                                                             |

## Processing activity: analysis of data from connected sources

| Field                       | Value                                                                |
| --------------------------- | -------------------------------------------------------------------- |
| Purpose                     | (e.g. sales reporting)                                               |
| Source systems              | (data sources configured in Kpivia)                                  |
| Data subjects               | (customers, employees, ...)                                          |
| Categories of data          | (flag PII columns in the catalogue; list them)                       |
| Special categories (Art. 9) | Yes / No; if yes, complete a [DPIA](dpia-template.md)                |
| Recipients                  | Kpivia users with access (see roles and policies)                    |
| Retention                   | Result cache `KPIVIA_QUERY_CACHE_TTL`; exports per policy            |
| Security measures           | Data permissions, row and column policies, masking, audit of queries |
