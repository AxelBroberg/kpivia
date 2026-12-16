# ADR-0015: Multi-factor authentication

- Status: Accepted
- Date: 2026-12-16

## Context

Issue #12 adds a second factor (authenticator apps, passkeys, recovery codes)
and an instance policy that can require it. Sign-in so far creates a session
as soon as the password is correct, so the design must keep a half-finished
sign-in from ever acting as a session, work with several replicas, and not
give attackers a second place to guess.

## Decision

- **Pending state in the database, not in a session.** A correct password for
  a user with a second factor creates a row in `auth_challenges` (hashed
  opaque token, five minute lifetime) and returns it in the response body.
  `POST /api/v1/auth/mfa/verify` completes it and creates the session
  (`auth_method` `mfa`). Any replica can finish a sign-in, and no cookie or
  session exists until then. The failure counter is not reset by the
  password step, only by a completed sign-in.
- **Same defences as passwords.** The second step uses the per-IP limiter and
  the per-account lockout, returns one error for every failure, and compares
  in constant time. Five failures delete a challenge.
- **TOTP with the standard library.** RFC 6238 is about 40 lines; secrets are
  encrypted with `internal/crypto` (registered for `kpivia keys rotate`) and
  the last accepted time step is stored per user, so a code cannot be reused.
  The `qrcode` npm package draws the QR code in the browser, lazy-loaded so
  the initial bundle is unaffected.
- **WebAuthn with `github.com/go-webauthn/webauthn`.** Parsing and verifying
  attestation and assertion objects (CBOR, COSE keys, authenticator data,
  signature counters, origin and relying party checks) is security-critical
  and easy to get subtly wrong; this is the maintained, widely used Go
  implementation. The relying party is derived from `KPIVIA_PUBLIC_URL`;
  without it passkeys are off. Passkeys are discoverable credentials and can
  sign in without a password (user verification required, so it counts as two
  factors) or serve as the second step.
- **Recovery codes** are 10 random 80-bit codes, stored as SHA-256 hashes,
  generated with the first factor, replaced as a set after re-confirming the
  password.
- **Policy** `mfa.required` (`off`, `all`, `privileged`) lives in a small
  `auth_settings` table (there was no settings mechanism). "Privileged" means
  holding `users.manage`, `roles.manage`, `settings.manage` or
  `tokens.manage`, evaluated by `internal/authz` through a hook, so
  `internal/auth` does not import it.
- **Enforcement by restriction, not refusal.** A password-only session of a
  user the policy covers gets `MFAEnrolmentRequired`, computed on every
  request, so policy changes apply at once. `internal/api` allows such a
  session only the enrolment operations and answers `403
  mfa_enrolment_required` for the rest. Enrolling upgrades the session
  (`auth_method` `mfa`) in place.
- **Re-authentication window.** Removing a factor and regenerating recovery
  codes need the password confirmed within ten minutes
  (`POST /api/v1/auth/reauthenticate`), so a hijacked idle session cannot
  strip the second factor. Adding a factor (authenticator app, passkey)
  needs it too once the user already has one; enrolling the first factor
  does not, so a session restricted to enrolment keeps working. Enrolling
  or signing in with a second factor never refreshes the confirmation time
  (`authenticated_at`): only signing in or `reauthenticate` does. Sessions
  that have no password to confirm (OIDC and SAML sign-ins of users without
  one) cannot call `reauthenticate`; they count as recent for the window
  after their own sign-in and must sign in through the identity provider
  again after that.

## Consequences

- A user with a second factor can never fall back to the password alone, even
  if encryption keys or `KPIVIA_PUBLIC_URL` go missing: sign-in fails closed.
- API tokens are not covered by the policy; they can only be created from a
  full session.
- Losing every factor and every recovery code needs an administrator
  (`users.manage`) or, for the last administrator, the operator command
  `kpivia users reset-mfa --email <address>` (audited as `auth.mfa.reset`;
  documented in `docs/operations/authentication.md`).
- Attestation is not used for trust decisions: Kpivia does not restrict
  which authenticator models may be registered.
