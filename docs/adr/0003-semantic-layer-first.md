# ADR-0003: Semantic layer as the core query abstraction

- Status: Accepted
- Date: 2026-12-15

## Decision

All non-SQL querying (query builder, dashboards, API, alerts, AI assistant) goes through the semantic layer, which compiles to dialect SQL. Raw tables are implicitly modelled so it works without curation. Row/column security is enforced in the compiler, giving one place to govern data access. Raw SQL is a separate, permissioned capability.

## Consequences

Consistent metrics everywhere and a single enforcement point for policies. The compiler is security-critical and gets golden tests per dialect plus fuzzing.
