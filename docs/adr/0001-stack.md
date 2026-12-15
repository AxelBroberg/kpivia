# ADR-0001: Go modular monolith backend, React + TypeScript frontend

- Status: Accepted
- Date: 2026-12-15

## Context

Kpivia must be fast, easy to self-host, secure, and able to talk to many databases concurrently. Common choices in the BI space: Python (Superset), Clojure/JVM (Metabase), TypeScript/Node (Cube, Evidence), Go (Grafana).

## Options considered

1. **Go backend + React/TS SPA.** Single static binary, low memory, first-class concurrency and cancellation via `context`, strong standard crypto/TLS, mature DB drivers, excellent security tooling (`govulncheck`). Proven for this class of product (Grafana).
2. **TypeScript full stack (Node/Bun).** One language end-to-end and shared types. Weaker at CPU-bound work and long-lived concurrent query streams; larger dependency surface (npm supply-chain risk); heavier runtime image.
3. **Python (FastAPI).** Best data ecosystem (sqlglot, pandas) but slower, GIL-bound concurrency, complex packaging for self-hosting.
4. **Rust.** Top performance and safety, but slower iteration and fewer mature database drivers for long-tail connectors.

## Decision

Option 1. A modular monolith in Go (one deployable, clear internal module boundaries), React 19 + TypeScript SPA embedded in the binary. Shared types come from the OpenAPI spec (ADR-0006) rather than a shared language.

## Consequences

- Need our own SQL compiler and dialect layer (no sqlglot); mitigated by a narrow, well-tested compiler targeting generated SQL rather than parsing arbitrary SQL.
- Two languages in the repo; mitigated by codegen and clear ownership.
