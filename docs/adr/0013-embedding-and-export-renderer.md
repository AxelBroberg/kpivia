# ADR-0013: Signed embeds and the export renderer

- Status: Accepted
- Date: 2026-12-16

## Context

Dashboards must be embeddable in other products without giving the embedding
page more access than intended (#46), and PDF/PNG exports need a browser to
draw charts (#47). Both widen the attack surface: embeds put Kpivia in someone
else's page, and a headless browser executes content from the app.

## Decision

**Embeds**

- An embed is a record per dashboard: an id, an origin allowlist, an optional
  set of locked parameters and user attributes, and a random secret. The
  secret is shown once, stored encrypted through `internal/crypto` (envelope
  encryption) with a hash for lookup, and can be rotated or revoked.
- The embedding application's server mints a short-lived token with the
  secret. The token is scoped to one dashboard, carries the locked filter
  values, and carries user attributes that feed row policies through the
  ADR-0007 policy context. It never carries or implies a role: an embed
  cannot read anything the dashboard's own queries and the attribute-driven
  policies would not return, and cannot reach another dashboard, question or
  API route.
- The embed route is the only route with a per-route `frame-ancestors` set
  from the allowlist; the global CSP stays strict. No cookies are used.
- Audited: create, rotate, revoke, and failed use. Successful use is counted,
  not logged per request.

**Renderer**

- PDF/PNG export is done by an optional headless Chromium sidecar, shipped as a
  separate image and compose profile, off by default and not part of the main
  image.
- It receives a short-lived render token valid for one render-only route, and
  its network is limited to the Kpivia app.
- Without the sidecar, exports fall back to print CSS and the UI says so.

## Consequences

- Operators who never enable embedding or the renderer carry none of the extra
  surface.
- Secrets in embeds make rotation a normal operation; old tokens die within
  their short lifetime.
- The sidecar needs its own image build, scan and update cadence.
