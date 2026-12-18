# ADR-0039: Open-core model: Community, Business and Enterprise editions

- Status: Accepted
- Date: 2026-12-18

Issue #179 asked for this record as "ADR-0011"; that number is already used by the dbt import ADR, so it takes the next free one.

## Context

Kpivia is a self-hosted BI platform under AGPL-3.0-only. The project needs revenue to be sustainable while staying a real open-source product that people can run, audit and contribute to. The owner holds all copyright (every commit so far is by one author), so dual-licensing is possible today. Decision taken 2026-12-15, delegated by the owner: open-core.

## Decision

- **Community edition** is the AGPL-3.0-only code in this repository. It is free, complete and self-hostable.
- **Business and Enterprise editions** add features that live in a separate `ee/` directory under a commercial licence (layout and licence text arrive with #183). They are unlocked by an **offline signed licence key**: the server verifies the signature locally, never contacts a licensing service and never phones home. Without a valid key the server behaves as Community. An expired key degrades to Community behaviour and never deletes or hides data.
- **Hosted Cloud** may follow later as a service on the same code. It is not part of this decision.
- **This ADR does not change `LICENSE`.** `LICENSE` stays unmodified until the commercial licence text has been reviewed by the owner and #183 is done.

### Tier matrix

| Area | Community (AGPL, free) | Business | Enterprise |
|---|---|---|---|
| Dashboards, charts, SQL editor, semantic layer, schedules, alerts | yes | yes | yes |
| Local accounts, RBAC basics, MFA and passkeys, OIDC SSO | yes | yes | yes |
| Encryption, tamper-evident audit log and viewer, GDPR toolkit, hardening guide | yes | yes | yes |
| Extracts within the free quota | yes | yes | yes |
| Extracts beyond quota (#133-#142), further connectors (#59) | no | yes | yes |
| Git sync (#165-#166), impact analysis (#162-#163) | no | yes | yes |
| Write-back and input workflows (#157-#159) | no | yes | yes |
| AI assistant extensions (#62-#63) | no | yes | yes |
| Microsoft 365 embedding (#171-#175) | no | yes | yes |
| SAML and SCIM (#54), workspaces (#55) | no | no | yes |
| Customer-managed keys and KMS (#56), SIEM streaming (part of #15) | no | no | yes |
| White-label (#60) | no | no | yes |
| Support | community | business hours | contractual SLA |

The matrix assigns only features that are **not yet released** (see the rule below); the issue numbers are the tracking issues. Moving a feature between Business and Enterprise before it ships is a product decision and needs no new ADR; changing the free list or the rule below does.

Proposed pricing, to be tested and kept out of the code: Business EUR 450 per month including 10 users and then EUR 10 per user per month; Enterprise from EUR 15,000 per year; viewer seats at 25 percent. Seat metering is advisory in the admin UI (#185), never a hard stop for people viewing existing content.

### What always stays free, and why

MFA and passkeys, OIDC SSO, local accounts, RBAC basics, encryption, the tamper-evident audit log and its viewer, the GDPR toolkit, the hardening guide, dashboards, the SQL editor, charts, schedules and alerts.

- Security basics must not depend on a budget: a free tier that is insecure by design harms users and the project's reputation.
- A BI tool is not usable without the core authoring and delivery features, so gating them would make Community a demo rather than a product.
- Compliance evidence (audit log, GDPR tooling) is what lets small organisations adopt Kpivia at all, and adoption is how paid tiers get found.

The paid tiers sell what larger organisations need and pay for: enterprise identity lifecycle (SAML, SCIM), isolation and key control, integrations, governance workflows, white-labelling and support commitments.

### Never gate a released feature

- A feature that is merged to `main` and released is never moved behind a licence key and never removed from Community.
- Only unbuilt features are gated. A feature built for a paid tier is written normally in `internal/...` with an entitlement check (`license.Require(ctx, feature)`, #181-#182). Nothing creates `ee/` until #183 lands.
- Enforcement is mechanical where possible: the entitlement list names features by identifier, and #182 adds a test that fails if a feature that already shipped is added to it.
- Security fixes go to every edition at the same time.

### Contributions and trademark

Outside contributions need a contributor licence agreement so that the owner can offer code under both licences (#180). The Kpivia name and logo are covered by a trademark policy (#180). No outside PR is merged before the CLA exists.

## Alternatives considered

- **Cloud only (hosted SaaS, no self-hosted paid tier).** Contradicts the self-hosted nature of the product and the data-sovereignty audience, and makes the owner a processor of every customer's data from day one (GDPR, liability, operations). Kept as a later addition, not the model.
- **Support and services only.** Lowest friction and no licence split, but revenue scales with the owner's hours, and large buyers want features such as SAML/SCIM and key control, not only help. Support is still sold, as part of the tiers.
- **BSL or FSL (source-available, converting later) for the whole product.** Simple to explain and protects against cloud resellers, but it ends the open-source status that AGPL gives, breaks the promise made to users and contributors, narrows adoption and contributions, and a relicence of released code would be a breach of trust. AGPL already addresses the reseller concern: a hosted modified service must publish its source.
- **Gate by usage limits only (open features, capped users).** Rejected as the sole lever: it punishes growth and pushes people to fork around the cap. Seat counts are used within the paid tiers only.
- **Phone-home or online activation.** Rejected: incompatible with air-gapped and regulated installations and with the project's privacy stance (telemetry off by default).

## Consequences

- Two licences coexist; every file declares its own (SPDX). The commercial text, the `ee/` layout and licence-file tooling are separate work (#183) and need legal review.
- A signed-key service and key issuance (#186, private) become part of operations; losing the signing key is a serious incident and needs a rotation plan.
- Contributors must sign the CLA (#180); some contributors will decline, which is accepted.
- Roadmap and website must state plainly which features are free; the "never gate released features" promise is part of the marketing and must be kept.
- As soon as the project sells licences it is a manufacturer in the sense of EU product rules (Cyber Resilience Act, Product Liability Directive); this is tracked in the legal readiness review and needs a lawyer.

## Implementation notes (#183)

- Layout: `ee/` (Go) and `web/src/ee/` (web), each with its own `LICENSE` holding the draft Kpivia Commercial License text (not reviewed by a lawyer; the root `LICENSE` is unchanged). Files there carry `SPDX-License-Identifier: LicenseRef-Kpivia-Commercial`.
- Enforcement: `scripts/check-spdx.sh` (CI job `SPDX headers`) requires the right identifier per directory and identical `LICENSE` files; depguard forbids `internal/**` importing `ee/`.
- Wiring: `ee.Register()` returns `app.Option`s; `cmd/kpivia/ee_register.go` calls it, and `ee_community.go` (build tag `community`) returns none.
- Community build: `go build -tags community`, `make build-community`, `make docker-community` or `docker build --build-arg BUILD_TAGS=community`. CI builds with the tag and fails if the binary's dependencies include `ee/`.
