# ADR-0002: PostgreSQL as the only required infrastructure

- Status: Accepted
- Date: 2026-12-15

## Context

Every extra service (Redis, Kafka, Elasticsearch) adds operational cost, attack surface and NIS2 asset-management overhead for self-hosters.

## Decision

PostgreSQL (16+, 18 recommended) is the single required dependency. It stores metadata, sessions and the audit log; background jobs use River (Postgres-backed queue); search uses full-text + `pg_trgm`; cross-node notifications use `LISTEN/NOTIFY`. Optional: S3-compatible storage for large exports/cache, renderer sidecar for PDF/PNG.

## Consequences

Simple installs and backups (one database). If job volume ever outgrows Postgres, the queue sits behind an interface and can be swapped.
