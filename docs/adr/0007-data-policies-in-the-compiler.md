# ADR-0007: Row- and column-level security enforced by the semantic compiler

- Status: Accepted
- Date: 2026-12-15

## Context

Kpivia needs row-level security (a sales rep sees only their region) and column-level security (masking personal data) that holds for every way data leaves the system: the query builder, the HTTP API, dashboards, alerts, exports and the result cache (#32). Enforcing it in each caller, or rewriting finished SQL, is easy to get wrong and hard to test.

## Decision

- **One enforcement point.** Policies are applied by `semantic.Compile`, given the caller's `Principal` (groups, user attributes, an administrator flag) and the installation's `PolicySet`. Every semantic query is compiled, so every path is covered. Row policies become bound conditions in the generated SQL; masked dimensions become typed NULLs; denied dimensions and filters or measures over protected columns are rejected with `semantic.ErrPolicyDenied` (HTTP 403).
- **Fail closed.** Policies without a principal is an error; a missing user attribute matches no rows; protection follows source columns, so a second dimension over the same column is protected too; filtering on a masked column is denied, since filters reveal values.
- **Cache safety by construction.** Results are cached by `Compiled.CacheKey()` (data source, SQL and bound values), and policies are part of the SQL and values, so users with different restrictions never share a cache entry.
- **Raw SQL.** Native SQL cannot be policed. `semantic.Restricts` reports whether any policy restricts a principal on a data source; the SQL editor refuses raw SQL in that case, in addition to the `query.sql` permission.
- **Separate administration.** Policies are stored apart from models (`semantic_policies`, one versioned document) and need the `policies.manage` permission, so model editors cannot weaken them. Model changes are validated against the policies, so a policy can never silently stop matching.
- Row policies attach to models. A policy applies whenever its model takes part in a query; a policy may filter on a joined model (`customers.country` on `orders`), which joins it in.

## Consequences

Callers only pass the principal; there is no per-endpoint security code to forget. The cost is that restricted users cannot use the SQL editor on restricted data sources, and administrators must put policies on every model that holds sensitive rows (a policy on `customers` does not restrict `orders` unless `orders` has its own policy).
