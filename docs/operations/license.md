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
