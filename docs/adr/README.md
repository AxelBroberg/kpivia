# Architecture decision records

We record significant decisions using a lightweight MADR format. Status is one of Proposed, Accepted, Superseded.

| ADR                                                | Title                                                                      | Status   |
| -------------------------------------------------- | -------------------------------------------------------------------------- | -------- |
| [0001](0001-stack.md)                              | Go modular monolith backend, React + TypeScript frontend                   | Accepted |
| [0002](0002-postgres-only-infrastructure.md)       | PostgreSQL as the only required infrastructure                             | Accepted |
| [0003](0003-semantic-layer-first.md)               | Semantic layer as the core query abstraction                               | Accepted |
| [0004](0004-duckdb-embedded-engine.md)             | Embedded DuckDB for files, blending and result cache                       | Accepted |
| [0005](0005-echarts.md)                            | Apache ECharts for visualisations                                          | Accepted |
| [0006](0006-openapi-first.md)                      | OpenAPI-first HTTP API                                                     | Accepted |
| [0007](0007-data-policies-in-the-compiler.md)      | Row- and column-level security enforced by the semantic compiler           | Accepted |
| [0008](0008-query-result-cache.md)                 | Query result cache partitioned by policy context                           | Accepted |
| [0009](0009-content-model.md)                      | Content items, collections and versions                                    | Accepted |
| [0010](0010-extracts.md)                           | Extracts: scheduled copies of source data in embedded DuckDB               | Accepted |
| [0011](0011-dbt-import-as-conversion.md)           | dbt semantic models are imported by conversion, exactly or not at all      | Accepted |
| [0012](0012-git-sync-through-the-cli.md)           | Git sync of models is a CLI the operator runs, not an integration          | Accepted |
| [0013](0013-spreadsheet-engine.md)                 | Spreadsheet engine: formulas and steps compiled over the semantic compiler | Accepted |
| [0014](0014-embedding-and-export-renderer.md)      | Signed embeds and the export renderer sidecar                              | Accepted |
| [0015](0015-multi-factor-authentication.md)        | Multi-factor authentication                                                | Accepted |
| [0016](0016-oidc-sso.md)                           | OpenID Connect single sign-on                                              | Accepted |
| [0017](0017-insights.md)                           | Insights: driver analysis, anomaly detection and metric digests            | Accepted |
| [0018](0018-lineage.md)                            | Lineage and impact analysis                                                | Accepted |
| [0019](0019-scim-provisioning.md)                  | SCIM 2.0 provisioning                                                      | Accepted |
| [0020](0020-saml-sso.md)                           | SAML 2.0 single sign-on                                                    | Accepted |
| [0021](0021-input-tables.md)                       | Governed input tables (write-back foundation)                              | Accepted |
| [0022](0022-microsoft-365-embedding.md)            | Microsoft 365 embedding (SharePoint, Teams)                                | Accepted |
| [0023](0023-dashboard-inputs-and-parameters.md)    | Dashboard input widgets and what-if parameters                             | Accepted |
| [0024](0024-data-apps.md)                          | Data apps with actions, approvals and webhooks                             | Accepted |
| [0025](0025-git-sync-of-content.md)                | Git sync of content: ids kept, references by name                          | Accepted |
| [0026](0026-promotion-between-installations.md)    | Promotion between installations is an approved, recorded, reversible push  | Accepted |
| [0027](0027-input-tables-in-the-semantic-layer.md) | Input tables in the semantic layer                                         | Accepted |
| [0028](0028-paginated-reports.md)                  | Paginated reports: banded definition, native layout engine and PDF         | Accepted |
| [0029](0029-documents.md)                          | Documents: one authoring unit for queries, reports, variables and controls | Accepted |
| [0030](0030-pwa-and-offline-snapshots.md)          | Installable PWA and opt-in encrypted offline dashboard snapshots           | Accepted |
