# License key

Kpivia Community is free (AGPL-3.0). Business and Enterprise features that are not yet released are unlocked by a license key: a signed token that the server verifies offline. Nothing is sent anywhere, before or after the key is installed. Core security (MFA, SSO, encryption, the audit log, the GDPR toolkit) and everything already released stay free.

| Variable | Default | Description |
|---|---|---|
| `KPIVIA_LICENSE_KEY` | unset | The license key. |
| `KPIVIA_LICENSE_FILE` | unset | A file containing the key (for Docker/Kubernetes secrets). Set only one of the two. |

Unset runs Community. A key set here is managed by the environment: it cannot be changed in the admin UI. Without it, an administrator can upload a key in **Admin > License** (see below).

## Format

The key is a compact JWS signed with Ed25519 (`alg: EdDSA`). The header carries a `kid`; the binary trusts a fixed list of issuer public keys, so keys can be rotated by releasing a binary that knows the new one. Claims: license id (`lid`), `company`, `plan` (`business` or `enterprise`), `features`, `seats`, `viewer_seats`, `nbf`, `exp` and an optional `instance_id`.

`nbf` and `exp` are widened by 24 hours so that a wrong clock on an air-gapped host does not lock anyone out. An unknown `kid`, a bad signature, tampered claims or a different algorithm are rejected.

## Development

`go run ./cmd/licensedev keygen|sign|verify` generates test keys and licenses. It is a development tool for tests; the issuing service for real keys is separate.

## What a license changes

`GET /api/v1/license` (any signed-in user) returns the edition, the state of the key and the paid features that are on; the key itself is never returned. The web app uses it to show locked features with an upgrade hint.

| Status | Paid features |
|---|---|
| `community` (no key) | off |
| `active` | on |
| `grace` (expired less than 30 days ago) | on, with a warning |
| `expired`, `not_yet_valid`, `invalid` | off |

Only features that are not yet released are ever gated. Expiry never touches your data or the Community features: dashboards, the SQL editor, charts, schedules, alerts, MFA and passkeys, OIDC SSO, local accounts, RBAC, encryption, the audit log and the GDPR toolkit. A key that does not verify does not stop the server; it runs as Community and the status says why.

A gated API operation answers `403` with problem code `feature_locked` and the members `feature`, `requiredPlan` and `licenseStatus`. For developers: declare `x-kpivia-feature: <feature>` on the operation in `api/openapi.yaml` (checked after the permission), or call `license.Require(ctx, feature)` in the handler.

## Seat metering

The license covers a number of full seats (`seats`) and viewer seats (`viewer_seats`). Kpivia counts them locally; nothing is sent anywhere.

- A person is **active** when they are enabled and signed in, or were created, within the last 30 days. Service accounts are not people and are not counted.
- A person is a **full user** when they hold any role other than Viewer (directly or through a group, so Auditor counts), and a **viewer** when they hold only Viewer or no role.
- A limit of 0 means the license sets none for that kind; it is only reported.
- Usage is recomputed every 15 minutes by the worker and whenever an administrator opens the usage.

| Usage | What happens |
|---|---|
| Within the seats | Nothing. |
| All seats used | Administrators see a banner. |
| Over the seats | A banner, an audit event (`license.seat_overage`) and a 14-day courtesy window starts. Nothing is refused. |
| Over the seats after the 14 days | Activating a **new** person is refused: accepting an invite, re-enabling a disabled person, and a first sign-in through single sign-on or SCIM (`seat_limit_reached`). The refusal is audited (`license.activation_refused`). |
| Back within the seats | The window is cleared (`license.seat_overage.resolved`). |

People who are already active are never locked out and nothing is deleted or disabled. An expired license beyond its grace period, and Community, have no seat limit.

`GET /api/v1/admin/license/seats` (permission `settings.manage`) returns the usage. Prometheus gauges `kpivia.license.seats.used` and `kpivia.license.seats.limit` (label `kind`: `named`, `viewer`) and `kpivia.license.seats.over` report the last refresh.

### Usage report

`GET /api/v1/admin/license/usage-report` (permission `settings.manage`) returns a signed report for usage-based billing: license id, plan, the counts and the limits, and the instance id. It holds no names or email addresses. An administrator downloads it and decides whether to send it; Kpivia never sends it. The signature is an HMAC-SHA256 keyed from the license key, so the issuer, who holds the key it issued, can verify it. The `payload` is base64url of the JSON.

## Admin page

**Admin > License** (permission `settings.manage`) shows the edition and status, the company, the license id, the expiry and when paid features stop, the **instance id** (quote it when you ask for an instance-bound license), who set the key, and the seat usage against the limits. It also downloads the signed usage report.

An administrator can paste a key to activate or replace it **without a restart**, and remove an uploaded key. The key is verified offline first; a key that is not genuine, belongs to another installation or has expired beyond the 30-day grace period is refused with the reason and nothing changes. The uploaded key is stored encrypted (`internal/crypto`, so uploading needs `KPIVIA_ENCRYPTION_KEYS`, and `kpivia keys rotate` re-wraps it) and picked up by every replica within a minute. A key from `KPIVIA_LICENSE_KEY` or `KPIVIA_LICENSE_FILE` takes precedence and is read-only in the UI.

API: `GET`, `PUT` (`{"key": "..."}`) and `DELETE /api/v1/admin/license`. The key is never returned, logged or put in an audit event.

## Audit events and metrics

| Audit action | When |
|---|---|
| `license.change` | A key was uploaded or replaced (success, with the previous and new license id, plan, seats and expiry) or refused (failure, with the reason). |
| `license.remove` | The uploaded key was removed. |
| `license.expiry_warning` | Once per stage and license: 30, 14, 7 and 1 days before expiry (`stage` `expires_30d`, `expires_14d`, `expires_7d`, `expires_1d`), at expiry (`expired`) and when the grace period ends (`grace_ended`). A renewed license warns afresh. |
| `license.seat_overage`, `license.seat_overage.resolved`, `license.activation_refused` | See seat metering. |

Prometheus (`/metrics`, when enabled): `kpivia_license_info{status,plan}` (always 1), `kpivia_license_expiry_seconds` and `kpivia_license_grace_seconds` (negative after the date; absent without a license), `kpivia_license_seats_used{kind}`, `kpivia_license_seats_limit{kind}` and `kpivia_license_seats_over`. Suggested alert: `kpivia_license_expiry_seconds < 14 * 86400`.
