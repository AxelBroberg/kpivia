# ADR-0022: Microsoft 365 embedding (SharePoint, Teams)

- Status: Accepted
- Date: 2026-12-16

## Context

Epic #175 puts dashboards and KPIs inside SharePoint pages (an SPFx web part,
#171) and Teams tabs (#172) with each viewer seeing only their own data
(#173), and without weakening the strict global CSP (#174). ADR-0014 designed
signed embeds for third-party applications (#46, not built yet); Microsoft 365
is a different case: the host already knows who the viewer is and can obtain
an Entra ID token for them, so the viewer should be a real Kpivia user whose
roles, groups, user attributes and row and column policies (ADR-0007) apply
unchanged, not an anonymous token holder with attributes supplied by a host.

## Decision

**Routes and framing (#174).** Only the route tree `/embed/**` can be framed.
The global CSP and `X-Frame-Options: DENY` stay on every other route,
including the API. `KPIVIA_EMBED_FRAME_ANCESTORS` is a comma-separated
allow-list of https origins (`https://contoso.sharepoint.com`) and two presets
(`teams`, `office`) that expand to the Microsoft hosts. Wildcards are accepted
only as one leading label with at least two labels after it
(`https://*.sharepoint.com`); a bare `*`, `'self'`, `http:`, schemes alone,
paths and credentials are refused at startup. Unset means nothing may frame
Kpivia, also not `/embed`. On `/embed/**` with an allow-list the response
carries the global CSP with only `frame-ancestors` replaced, and no
`X-Frame-Options` (it cannot express an allow-list). Scripts, styles, images,
fonts and connections stay `'self'`: the Teams JS SDK is bundled, not loaded
from a CDN. Configuration is per instance by environment variable, like every
other setting that affects the security perimeter, and not editable from the
UI, so a compromised administrator session cannot widen framing.

**No cookies in embeds.** Third-party cookie blocking, partitioned storage and
`SameSite` rules make cookies unreliable in iframes, and a cookie that does
work in an iframe is a clickjacking and CSRF surface. Embed pages never read
or set Kpivia cookies. They hold a short-lived bearer token in memory only
(not in `localStorage`, `sessionStorage` or the URL) and send it in the
`Authorization` header. Because browsers do not attach it on their own, the
CSRF protections of cookie sessions are not needed for it.

**Identity: Entra ID token exchange (#173).** The host obtains an Entra ID
access token for Kpivia's own API (Teams: `authentication.getAuthToken`;
SPFx: `AadHttpClient`) and hands it to the embed page, which exchanges it at
`POST /api/v1/embed/microsoft/session` for an embed session.

- The exchange reuses the configured OpenID Connect provider (ADR-0016) of the
  tenant: the token's `iss` must equal the issuer of an enabled provider,
  which makes the provider list the tenant allow-list. Signature (RS256,
  ES256, PS256), issuer, expiry and not-before are verified by `go-oidc` with
  the provider's discovery document and key set, through the guarded HTTP
  client. The audience is checked by Kpivia against
  `KPIVIA_EMBED_MICROSOFT_AUDIENCES` (the application ID URI and client ID of
  the Entra app registration that exposes Kpivia's API); the `tid` claim must
  match the tenant in the issuer; only v2.0 tokens are accepted; the token
  must be a delegated user token: it needs an `scp` claim containing
  `KPIVIA_EMBED_MICROSOFT_SCOPE` (default `access_as_user`) and an `oid`.
  App-only tokens, ID tokens and tokens for other APIs fail one of these.
- The person is resolved by the same rules as an OIDC sign-in (linking,
  just-in-time provisioning, SCIM vouching, disabled accounts, group to role
  mapping with tracked grants), through the same code. The identity subject is
  `entra:<tid>:<oid>`, not `sub`, because `sub` is pairwise per client
  application and differs between Teams, SharePoint and the sign-in app.
  The email claim counts as verified only when Entra's `xms_edov` claim says
  the domain owner verified it; otherwise a person is linked only when SCIM
  provisioned them for that provider, or created on first use if the provider
  allows just-in-time provisioning.
- The embed session is an API token of kind `embed`: random `kpv_` secret,
  SHA-256 stored, owned by the resolved user, lifetime the shorter of 15
  minutes and the Entra token's expiry, and a fixed scope list limited to
  reading dashboards and running the queries they contain (`content.read`,
  `query.builder`, `query.sql`). Scopes only narrow: the viewer's own
  permissions and policies still decide, so each viewer sees only their own
  rows and columns, and an embed token cannot create content, change
  anything, mint further tokens or read admin APIs. Embed sessions do not
  appear in the user's token list and are purged after expiry. When one
  nears expiry the embed page asks the host for a fresh Entra token and
  exchanges again; no refresh token exists.
- MFA: Kpivia's MFA policy applies to Kpivia sign-ins, not to embed sessions.
  Whether the Entra token was issued after MFA is a Conditional Access matter
  in the tenant; the token's `amr` is not trusted to satisfy Kpivia's policy
  for anything else.
- Audited: `auth.embed.session.create` (user, provider, tenant) and
  `auth.embed.session.failed` with a fixed reason code (never token contents),
  rate limited by client address like other sign-in endpoints. Use of the
  token follows the API token audit rules (first use, then hourly).
- Nonce: Entra access tokens carry none. The replay window is the token's
  expiry (at most one hour) and the stolen token is only valid for this API
  audience. The host handshake (below) carries a random nonce that the embed
  page generates and the host echoes, so a reply that was not asked for is
  ignored.

**Host handshake.** The embed page runs a `postMessage` protocol with its
parent (SharePoint web part, or the Teams SDK in Teams). Messages are
accepted only from `window.parent` and only from an origin in the same
allow-list that frames the page (the page learns it from
`/api/v1/embed/config`, which returns the list and the audience to request); it
replies only to that origin, never `*`. The host sends theme (light, dark,
contrast) and locale; the page applies them. Dashboard, locked filters and the
read-only flag come from the embed URL (`/embed/dashboards/{id}?filters=...`),
which holds no secret.

**Teams and SharePoint packages.** `integrations/teams` holds the Teams app
manifest template, icons and a validation script run in CI; `integrations/
sharepoint` holds the SPFx web part, built in CI to a `.sppkg` that is
attached to releases. Neither contains tenant secrets, the Kpivia URL or
tenant IDs: the URL and client ID are build-time or property pane
configuration, and every secret stays in Entra and Kpivia.

## Consequences

- No new standing credential: embedding needs an Entra app registration and an
  enabled OIDC provider, nothing like a shared embed secret to rotate.
- Row and column policies, user attributes, audit attribution and roles work
  exactly as for signed-in users, because the principal is the user.
- Without `KPIVIA_EMBED_FRAME_ANCESTORS`, `KPIVIA_EMBED_MICROSOFT_AUDIENCES` or
  an enabled provider for the tenant the feature is inert and `/embed` cannot
  be framed.
- Real Entra, Teams and SharePoint behaviour cannot be exercised in CI; the
  manual test plan is in `docs/operations/microsoft-365.md`.
- Public-link and third-party signed embeds (#46) stay separate work and reuse
  only the `/embed` route tree and its framing rules.
