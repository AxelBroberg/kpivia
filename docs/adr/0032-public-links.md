# ADR-0032: Public dashboard links

- Status: Accepted
- Date: 2026-12-17

## Context

Issue #45 asks for sharing with users and groups (done, ADR-0009), and for
public links that are off by default, expiring, optionally password protected
and under administrator control. A public link lets a person without an
account see a dashboard. That is the most exposed feature Kpivia has, so the
decisions below favour the smallest surface that is still useful.

## Decision

- **Off by default, instance-wide switch.** `KPIVIA_PUBLIC_LINKS_ENABLED`
  (default `false`) is an environment variable, like the other settings that
  move the security perimeter (ADR-0022), so a compromised administrator
  session cannot turn it on. When it is `false` no link can be created and
  every existing link answers 404. Revoking stays possible.
- **Always expiring.** A link has a mandatory expiry, at most
  `KPIVIA_PUBLIC_LINKS_MAX_LIFETIME` ahead (default 30 days, up to a year).
- **Secret in the URL, stored hashed.** The link is `/p/<secret>` with 256 bits
  of randomness and the prefix `kpl_`. Only the SHA-256 of the secret is
  stored; it is shown once. An unknown, expired or revoked link, a disabled
  feature and a vanished creator all answer the same 404. `Referrer-Policy:
  no-referrer` is already global.
- **Optional password.** Stored as Argon2id. A correct password is exchanged
  for an unlock token (HMAC over link id and expiry with a per-link key, one
  hour) sent in a header; it dies with the link. Ten wrong passwords lock the
  link for fifteen minutes (in memory per process; the Argon2 concurrency
  limit bounds guessing across processes).
- **Who sees what.** A link shows one dashboard with the data its *creator*
  may see: public requests act as the creator, with the token scope narrowed to
  `content.read` (so even an administrator's link grants no administration), and
  can reach only two operations: open the link and run a card of its dashboard.
  The creator's row and column policies, data source grants and access to the
  dashboard and its questions apply on every request. If the creator is
  disabled, deleted or loses access, the link stops working. Only users with
  `manage` on the dashboard (and `content.share`) create or revoke links.
- **No filters beyond the dashboard's own.** Viewers can use the dashboard's
  filter widgets and parameters as in the app, validated by the same code. They
  cannot run ad hoc queries or open questions, other dashboards or the API.
- **Audited.** Creating and revoking a link and failed password attempts emit
  audit events; opening a link is counted on the link (use count, last used),
  not logged per request.

## Consequences

- A leaked link shows the dashboard until it expires or is revoked; the password
  and short expiry are the mitigations, and the UI says so.
- Acting as the creator means cached results are partitioned by the creator's
  policy context, so a public view shares cache entries with the creator only.
- Per-link viewer attributes (row-level security for anonymous viewers) are
  not offered; signed embeds (ADR-0014, #46) are the tool for that.
