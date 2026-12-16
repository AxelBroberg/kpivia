# Data protection impact assessment (Article 35): template

Use when analysing special-category data, large-scale profiling or monitoring, or other high-risk processing in Kpivia.

## 1. Description

- Purpose and context of the analysis:
- Data sources and data categories (reference the catalogue PII flags):
- Data subjects and approximate numbers:
- Who can see the data (roles, groups, policies):
- Retention and deletion:
- Flow: source system, Kpivia (query, cache, export), recipients.

## 2. Necessity and proportionality

- Legal basis and (for Art. 9 data) the condition relied on:
- Why this data is necessary; can aggregation, pseudonymisation or masking achieve the purpose?
- How data subjects are informed and how their rights are handled:

## 3. Risks to data subjects

| Risk                                               | Likelihood | Severity | Notes |
| -------------------------------------------------- | ---------- | -------- | ----- |
| Unauthorised access by a user                      |            |          |       |
| Re-identification from aggregated results          |            |          |       |
| Leakage through exports or links                   |            |          |       |
| Excessive retention in cache, exports or audit log |            |          |       |
| Loss or corruption                                 |            |          |       |

## 4. Measures

Tick those applied and describe them: row-level policies; column masking or hiding of PII; minimum-necessary roles; short result-cache TTL or cache disabled; exports disabled or capped; audit export to SIEM with alerts; encryption at rest and in transit; access reviews; training.

## 5. Outcome

- Residual risk accepted by:
- DPO advice:
- Consultation of the supervisory authority required (Art. 36)? Yes / No
- Review date:
