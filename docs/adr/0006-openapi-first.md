# ADR-0006: OpenAPI-first HTTP API

- Status: Accepted
- Date: 2026-12-15

## Decision

`api/openapi.yaml` (OpenAPI 3.1) is the source of truth. Go server interfaces are generated with `oapi-codegen` (strict server); the TypeScript client with `openapi-typescript` + `openapi-fetch`. Errors use RFC 9457 problem+json. CI lints the spec and fails on breaking changes to released versions.

## Consequences

The SPA, CLI, embeds and third parties use one contract. Every endpoint is documented by construction, and permission declarations can be attached as vendor extensions (`x-kpivia-permission`) and tested.
