# Kpivia roadmap

Kpivia is delivered in phases. Each phase has a GitHub milestone, an epic issue and feature issues. Security and compliance work is built into every phase rather than bolted on at the end; see [security-compliance.md](security-compliance.md).

Workflow: one branch per issue (`feat/<issue>-short-name`), PR to `main` with required CI, squash merge, Conventional Commits.

| Phase | Theme                           | Epic                                                   |
| ----- | ------------------------------- | ------------------------------------------------------ |
| 0     | Foundations                     | [#9](https://github.com/AxelBroberg/kpivia/issues/9)   |
| 1     | Identity, access and audit      | [#18](https://github.com/AxelBroberg/kpivia/issues/18) |
| 2     | Data sources and query engine   | [#28](https://github.com/AxelBroberg/kpivia/issues/28) |
| 3     | Semantic layer                  | [#35](https://github.com/AxelBroberg/kpivia/issues/35) |
| 4     | Exploration and visualisation   | [#42](https://github.com/AxelBroberg/kpivia/issues/42) |
| 5     | Dashboards and sharing          | [#49](https://github.com/AxelBroberg/kpivia/issues/49) |
| 6     | Scheduling, alerts and delivery | [#53](https://github.com/AxelBroberg/kpivia/issues/53) |
| 7     | Enterprise and governance       | [#61](https://github.com/AxelBroberg/kpivia/issues/61) |
| 8     | AI assistant (optional)         | [#64](https://github.com/AxelBroberg/kpivia/issues/64) |
| 9     | Hardening and 1.0 release       | [#70](https://github.com/AxelBroberg/kpivia/issues/70) |

## Phase 0: Foundations

Repository, tooling, CI/CD, security pipeline and a running skeleton of server + SPA.

- [#1](https://github.com/AxelBroberg/kpivia/issues/1) Monorepo scaffold: Go server, React SPA, OpenAPI contract (`area:platform`)
- [#2](https://github.com/AxelBroberg/kpivia/issues/2) Metadata database: Postgres, pgx, sqlc, goose migrations (`area:platform`)
- [#3](https://github.com/AxelBroberg/kpivia/issues/3) CI pipeline: lint, test, build (`area:devops`)
- [#4](https://github.com/AxelBroberg/kpivia/issues/4) Security pipeline: CodeQL, govulncheck, OSV, gitleaks, Trivy (`area:security`)
- [#5](https://github.com/AxelBroberg/kpivia/issues/5) Container image, docker compose and release automation (`area:devops`)
- [#6](https://github.com/AxelBroberg/kpivia/issues/6) Observability baseline: OpenTelemetry and Prometheus (`area:platform`)
- [#7](https://github.com/AxelBroberg/kpivia/issues/7) Repository governance: SECURITY.md, CONTRIBUTING, templates, branch protection (`area:security`)
- [#8](https://github.com/AxelBroberg/kpivia/issues/8) Frontend design system and app shell (`area:frontend`)

## Phase 1: Identity, access and audit

Who can log in, what they can do, and a tamper-evident record of what happened.

- [#10](https://github.com/AxelBroberg/kpivia/issues/10) Crypto service: envelope encryption and key rotation (`area:security`)
- [#11](https://github.com/AxelBroberg/kpivia/issues/11) Local accounts with Argon2id and secure sessions (`area:identity`)
- [#12](https://github.com/AxelBroberg/kpivia/issues/12) Multi-factor authentication: TOTP and WebAuthn passkeys (`area:identity`)
- [#13](https://github.com/AxelBroberg/kpivia/issues/13) Single sign-on with OpenID Connect (`area:identity`)
- [#14](https://github.com/AxelBroberg/kpivia/issues/14) RBAC and resource permissions (`area:authz`)
- [#15](https://github.com/AxelBroberg/kpivia/issues/15) Tamper-evident audit log with SIEM export (`area:security`)
- [#16](https://github.com/AxelBroberg/kpivia/issues/16) API tokens and service accounts (`area:identity`)
- [#17](https://github.com/AxelBroberg/kpivia/issues/17) Admin console: users, groups, roles, settings (`area:frontend`)

## Phase 2: Data sources and query engine

Connect to databases safely and run fast, cancellable, permission-checked queries.

- [#19](https://github.com/AxelBroberg/kpivia/issues/19) Connector SDK and driver registry (`area:query-engine`)
- [#20](https://github.com/AxelBroberg/kpivia/issues/20) Connectors: PostgreSQL, MySQL/MariaDB, SQL Server, SQLite (`area:connectors`)
- [#21](https://github.com/AxelBroberg/kpivia/issues/21) Connectors: ClickHouse and DuckDB (`area:connectors`)
- [#22](https://github.com/AxelBroberg/kpivia/issues/22) File uploads: CSV, Excel, Parquet into embedded DuckDB (`area:connectors`)
- [#23](https://github.com/AxelBroberg/kpivia/issues/23) Schema sync and metadata catalogue (`area:query-engine`)
- [#24](https://github.com/AxelBroberg/kpivia/issues/24) Query execution: streaming, cancellation, limits (`area:query-engine`)
- [#25](https://github.com/AxelBroberg/kpivia/issues/25) Result cache: memory and Parquet tiers (`area:query-engine`)
- [#26](https://github.com/AxelBroberg/kpivia/issues/26) Data permissions: source, schema, table access (`area:authz`)
- [#27](https://github.com/AxelBroberg/kpivia/issues/27) Data source management UI (`area:frontend`)

## Phase 3: Semantic layer

Define metrics and business logic once, governed and reusable everywhere.

- [#29](https://github.com/AxelBroberg/kpivia/issues/29) Semantic model definitions and validation (`area:semantic`)
- [#30](https://github.com/AxelBroberg/kpivia/issues/30) Semantic SQL compiler with dialects (`area:semantic`)
- [#31](https://github.com/AxelBroberg/kpivia/issues/31) Advanced metrics: derived, ratio, cumulative, period-over-period (`area:semantic`)
- [#32](https://github.com/AxelBroberg/kpivia/issues/32) Row-level and column-level security policies (`area:authz`)
- [#33](https://github.com/AxelBroberg/kpivia/issues/33) Model editor UI (`area:frontend`)
- [#34](https://github.com/AxelBroberg/kpivia/issues/34) dbt and content-as-code import (`area:semantic`)

## Phase 4: Exploration and visualisation

Ask questions visually or in SQL and see the answer as the right chart.

- [#36](https://github.com/AxelBroberg/kpivia/issues/36) Visual query builder (`area:frontend`)
- [#37](https://github.com/AxelBroberg/kpivia/issues/37) SQL editor (`area:frontend`)
- [#38](https://github.com/AxelBroberg/kpivia/issues/38) Chart library: core visualisations (`area:viz`)
- [#39](https://github.com/AxelBroberg/kpivia/issues/39) Smart chart defaults and formatting (`area:viz`)
- [#40](https://github.com/AxelBroberg/kpivia/issues/40) Saved questions, collections and versioning (`area:content`)
- [#41](https://github.com/AxelBroberg/kpivia/issues/41) Global search and command palette (`area:content`)

## Phase 5: Dashboards and sharing

Interactive dashboards that are easy to build and safe to share.

- [#43](https://github.com/AxelBroberg/kpivia/issues/43) Dashboard canvas (`area:frontend`)
- [#44](https://github.com/AxelBroberg/kpivia/issues/44) Dashboard filters, cross-filtering, drill-down and drill-through (`area:frontend`)
- [#45](https://github.com/AxelBroberg/kpivia/issues/45) Sharing and permissions on content (`area:content`)
- [#46](https://github.com/AxelBroberg/kpivia/issues/46) Signed embedding (`area:content`)
- [#47](https://github.com/AxelBroberg/kpivia/issues/47) Exports with data-leakage controls (`area:security`)
- [#48](https://github.com/AxelBroberg/kpivia/issues/48) Dashboard performance (`area:query-engine`)

## Phase 6: Scheduling, alerts and delivery

Bring the data to people on time.

- [#50](https://github.com/AxelBroberg/kpivia/issues/50) Scheduled report subscriptions (`area:scheduling`)
- [#51](https://github.com/AxelBroberg/kpivia/issues/51) Alerts: thresholds, changes, missing data (`area:scheduling`)
- [#52](https://github.com/AxelBroberg/kpivia/issues/52) Cache refresh and materialisation schedules (`area:query-engine`)

## Phase 7: Enterprise and governance

Scale to larger organisations and stricter compliance regimes.

- [#54](https://github.com/AxelBroberg/kpivia/issues/54) SAML 2.0 and SCIM 2.0 provisioning (`area:identity`)
- [#55](https://github.com/AxelBroberg/kpivia/issues/55) Workspaces (multi-tenancy) with Postgres RLS (`area:platform`)
- [#56](https://github.com/AxelBroberg/kpivia/issues/56) External secret stores and KMS (`area:security`)
- [#57](https://github.com/AxelBroberg/kpivia/issues/57) GDPR toolkit (`area:compliance`)
- [#58](https://github.com/AxelBroberg/kpivia/issues/58) Usage analytics and access reviews (`area:compliance`)
- [#59](https://github.com/AxelBroberg/kpivia/issues/59) More connectors: Snowflake, BigQuery, Databricks, Trino, Oracle, Athena, Redshift (`area:connectors`)
- [#60](https://github.com/AxelBroberg/kpivia/issues/60) Theming and white-labelling (`area:frontend`)

## Phase 8: AI assistant (optional)

Natural language on top of the semantic layer, privacy-first.

- [#62](https://github.com/AxelBroberg/kpivia/issues/62) Pluggable LLM provider with privacy controls (`area:ai`)
- [#63](https://github.com/AxelBroberg/kpivia/issues/63) Natural language to question (`area:ai`)

## Phase 9: Hardening and 1.0 release

Ready for production in regulated environments.

- [#65](https://github.com/AxelBroberg/kpivia/issues/65) Helm chart and production deployment guide (`area:devops`)
- [#66](https://github.com/AxelBroberg/kpivia/issues/66) Hardening guide and compliance mapping pack (`area:compliance`)
- [#67](https://github.com/AxelBroberg/kpivia/issues/67) Performance and load testing (`area:platform`)
- [#68](https://github.com/AxelBroberg/kpivia/issues/68) Security testing: DAST, fuzzing, external pen test (`area:security`)
- [#69](https://github.com/AxelBroberg/kpivia/issues/69) Documentation site (`area:docs`)

## Extracts (Phase 2 extension)

Hyper-style scheduled copies of source data in embedded DuckDB, design in [ADR-0010](adr/0010-extracts.md). Epic [#142](https://github.com/AxelBroberg/kpivia/issues/142).

- [#133](https://github.com/AxelBroberg/kpivia/issues/133)
- [#134](https://github.com/AxelBroberg/kpivia/issues/134)
- [#135](https://github.com/AxelBroberg/kpivia/issues/135)
- [#136](https://github.com/AxelBroberg/kpivia/issues/136)
- [#137](https://github.com/AxelBroberg/kpivia/issues/137)
- [#138](https://github.com/AxelBroberg/kpivia/issues/138)
- [#139](https://github.com/AxelBroberg/kpivia/issues/139)
- [#140](https://github.com/AxelBroberg/kpivia/issues/140)
- [#141](https://github.com/AxelBroberg/kpivia/issues/141)

## Phase 10: Analyst productivity and integrations

Product extensions after the 1.0 core: spreadsheet-style analysis with groups, insights, write-back, lineage, Git sync, mobile and Microsoft 365 embedding. Compliance (audit, GDPR, policies) stays in scope for every item.

### Spreadsheet-style analysis ([#152](https://github.com/AxelBroberg/kpivia/issues/152))

- [#145](https://github.com/AxelBroberg/kpivia/issues/145) Analysis workbook: grid, formula language and expression compiler to SQL
- [#146](https://github.com/AxelBroberg/kpivia/issues/146) Function library: maths, text, date, logical and lookup functions
- [#147](https://github.com/AxelBroberg/kpivia/issues/147) Window, running, period-over-period and cumulative calculations
- [#148](https://github.com/AxelBroberg/kpivia/issues/148) Groups: summing, filtering and thresholding by and into groups
- [#149](https://github.com/AxelBroberg/kpivia/issues/149) Pivots, cross-tabs and multi-step analysis history
- [#150](https://github.com/AxelBroberg/kpivia/issues/150) Formula authoring experience: autocomplete, inline help and explain
- [#151](https://github.com/AxelBroberg/kpivia/issues/151) Performance: pushdown planning, sampling and extract-aware execution

### Insights, metric follow and digests ([#156](https://github.com/AxelBroberg/kpivia/issues/156))

- [#153](https://github.com/AxelBroberg/kpivia/issues/153) Follow a metric: personal and team digests
- [#154](https://github.com/AxelBroberg/kpivia/issues/154) Anomaly detection on metrics
- [#155](https://github.com/AxelBroberg/kpivia/issues/155) Why did this metric move: automatic driver analysis

### Write-back and data apps ([#160](https://github.com/AxelBroberg/kpivia/issues/160))

- [#157](https://github.com/AxelBroberg/kpivia/issues/157) Write-back foundation: governed input tables
- [#158](https://github.com/AxelBroberg/kpivia/issues/158) Input widgets on dashboards: forms, editable tables and what-if parameters
- [#159](https://github.com/AxelBroberg/kpivia/issues/159) Data apps: pages with actions and approval flows

### Lineage and impact analysis ([#164](https://github.com/AxelBroberg/kpivia/issues/164))

- [#161](https://github.com/AxelBroberg/kpivia/issues/161) Lineage graph from sources to dashboards
- [#162](https://github.com/AxelBroberg/kpivia/issues/162) Impact analysis and change warnings
- [#163](https://github.com/AxelBroberg/kpivia/issues/163) Data quality signals: freshness, certification and ownership

### Git sync and content as code ([#167](https://github.com/AxelBroberg/kpivia/issues/167))

- [#165](https://github.com/AxelBroberg/kpivia/issues/165) Git sync for models, metrics, policies and dashboards
- [#166](https://github.com/AxelBroberg/kpivia/issues/166) Environments and promotion

### Mobile and offline ([#170](https://github.com/AxelBroberg/kpivia/issues/170))

- [#168](https://github.com/AxelBroberg/kpivia/issues/168) Responsive and mobile dashboard layouts
- [#169](https://github.com/AxelBroberg/kpivia/issues/169) Installable PWA and offline snapshots

### Microsoft 365 embedding (SharePoint and Teams) ([#175](https://github.com/AxelBroberg/kpivia/issues/175))

- [#171](https://github.com/AxelBroberg/kpivia/issues/171) SharePoint SPFx web part for dashboards and KPIs
- [#172](https://github.com/AxelBroberg/kpivia/issues/172) Teams tabs and personal app
- [#173](https://github.com/AxelBroberg/kpivia/issues/173) Entra ID SSO pass-through to embedded dashboards
- [#174](https://github.com/AxelBroberg/kpivia/issues/174) Embedding security: frame-ancestors, CSP and cookie settings for Microsoft 365

## Milestone outcomes

- **After Phase 2:** an admin can install Kpivia, sign in with MFA/SSO, connect Postgres and run audited, permission-checked SQL.
- **After Phase 5 (MVP):** analysts build governed metrics, explore visually, and share dashboards securely. First tagged release (0.1).
- **After Phase 7:** enterprise-ready (SAML/SCIM, workspaces, KMS, GDPR toolkit, cloud warehouses).
- **After Phase 9:** 1.0 for regulated environments.

## Open decisions

- **License.** Decided: AGPL-3.0-only.
- **Product name and domain** for docs/site.
