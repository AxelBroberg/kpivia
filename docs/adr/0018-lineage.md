# ADR-0018: Lineage and impact analysis

- Status: Accepted
- Date: 2026-12-16

## Context

Epic #164 shows where data comes from and what breaks if something changes. The first part (#161) is a graph from data sources to dashboards. The risk is a graph that leaks: an edge or a count can reveal that a question, model or alert exists even if its name is hidden. A second risk is false confidence: saved SQL is free text, so what we read from it is a guess.

## Decision

**Computed on demand, stored nowhere.** `internal/lineage` builds the graph from the current definitions on each request: semantic models, saved questions and dashboards, extracts, alerts and subscriptions. There is no lineage table to keep in sync or to leak; a change to a definition shows up in the next request. The graph for an instance of realistic size (thousands of objects) builds in milliseconds. If that stops being true, a cache keyed by the viewer's access can be added without changing the API.

**Built only from what the caller may see.** The package is pure: it takes the objects its caller loaded and never reads a database. The API loads each source under the rule that already guards it: data sources through grants and `datasources.read`, models through `query.builder` (as `GET /semantic/models`), questions and dashboards through item and collection grants, extracts through `extracts.read`, and alerts and subscriptions through ownership (everyone's for `schedules.admin`). An object that is not loaded cannot appear, and neither can an edge to it. Alerts and subscriptions whose target the caller cannot see are dropped as well. Asking about an object the caller cannot see is a 404, as in ADR-0009. The endpoints require `content.read`; the per-object rules above do the filtering.

**Impact is the visible downstream.** Impact analysis lists what the caller can see that depends, directly or not, on an object. Paths through objects the caller cannot see are not followed, so the answer can understate the real impact; it never names or counts anything hidden. The change warnings in #162 can add an owner-facing view with the right authority.

**Exact and best-effort edges.** Edges from structured definitions (a model's table and column references, joins, measure and metric references, a semantic question's fields and segments, dashboard cards and filters, extract sources) are `exact`. Edges from parsing saved SQL (SQL questions and SQL models) are `best_effort` with a score from 0.3 to 0.9. The parser is a pattern matcher over comments, strings, `FROM`/`JOIN` names, comma joins and CTEs, not a SQL parser; it lowers the score for CTEs, subqueries, template placeholders and statements where it finds no table, and it links a name without schema to every matching table at a lower score. Scores multiply along a path, so an impact entry is `exact` only if some shortest path is exact throughout.

**Column level where the model knows it.** Dimensions, measures and metrics link to the columns of the model's table (`column`, `${column}` in expressions, filters) and to each other. SQL models and SQL questions have no column edges.

**Nodes are `kind:key`.** Examples: `question:<uuid>`, `measure:<model uuid>.<name>`, `table:<data source uuid>:<schema>.<table>`. Tables and columns have no object of their own; they exist when a model, extract or SQL refers to them.

## Consequences

- Reading lineage is not audited: it exposes no data, only structure the caller can already see.
- Impact for objects the caller cannot see is invisible to them; do not use it as the only check before deleting something.
- Follows (#153) and the query history do not create edges yet.
