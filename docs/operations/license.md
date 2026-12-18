# License key

Kpivia Community is free (AGPL-3.0). Business and Enterprise features that are not yet released are unlocked by a license key: a signed token that the server verifies offline. Nothing is sent anywhere, before or after the key is installed. Core security (MFA, SSO, encryption, the audit log, the GDPR toolkit) and everything already released stay free.

| Variable | Default | Description |
|---|---|---|
| `KPIVIA_LICENSE_KEY` | unset | The license key. |
| `KPIVIA_LICENSE_FILE` | unset | A file containing the key (for Docker/Kubernetes secrets). Set only one of the two. |

Unset runs Community.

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
