# ADR-0016: OpenID Connect single sign-on

- Status: Accepted
- Date: 2026-12-16

## Context

Issue #13 adds single sign-on with OpenID Connect (Keycloak, Entra ID, Okta,
Google Workspace and others). It must work next to local accounts and MFA
(ADR-0012), let administrators configure providers without restarting the
server, keep secrets encrypted, and give operators a way to require SSO
without risking a lock-out.

## Decision

- **Libraries.** `github.com/coreos/go-oidc/v3` for discovery, key-set
  handling and ID token verification (signature, issuer, audience, expiry),
  and `golang.org/x/oauth2` for the authorisation code exchange with PKCE
  (`S256` challenge and verifier). Verifying JWTs, rotating JWKS and handling
  provider quirks (token endpoint authentication style) is security-critical
  and easy to get subtly wrong; both are the maintained, widely used Go
  implementations. The nonce is compared by Kpivia against the stored value.
  Only `RS256`, `ES256` and `PS256` are accepted.
- **Providers live in the database** (`oidc_providers`), managed at runtime
  with `settings.manage`. The client secret is encrypted with
  `internal/crypto` (AAD `oidc_providers:<id>:client_secret`), registered in
  `app.EncryptedFields()` for key rotation and never returned by the API
  (`secretSet`). The callback URL derives from `KPIVIA_PUBLIC_URL`; without it
  (or without encryption keys) SSO is unavailable and says so.
- **Pending logins are server side** (`sso_login_states`): SHA-256 of the
  state, the nonce, the PKCE verifier (encrypted) and the return path, valid
  for ten minutes and deleted when read (single use). The browser holds only
  the state in a `__Host-` prefixed, `HttpOnly`, `SameSite=Lax` cookie, which
  binds the login to the browser that started it (login CSRF). `Lax` is
  required: the provider's redirect back is a cross-site top-level
  navigation. Any callback clears the cookie, so a failed attempt needs a
  fresh start.
- **Egress is guarded.** All provider traffic goes through a client built on
  `internal/datasource/netguard` (no loopback, private, link-local or cloud
  metadata addresses, unless the operator lists private ranges in
  `KPIVIA_SSO_EGRESS_ALLOW` for an identity provider on the internal network,
  the same convention as `KPIVIA_DELIVERY_EGRESS_ALLOW`; link-local and metadata
  stay refused; a blocked address reports the same generic `unreachable` code
  as any other failure so the form cannot probe the network; before this
  decision private ranges were reachable; DNS answers pinned between check and connect, no proxy from the
  environment), accepts only `https` (`http` only for `localhost`,
  `127.0.0.1`, `::1`, so that CI can use a container), checks every request,
  including the endpoints named in a discovery document and redirects, has
  hard timeouts, follows at most three redirects and fails responses over
  1 MiB. The connection test reports fixed messages and never echoes what the
  provider said.
- **Identities, linking and provisioning.** `sso_identities` has
  `unique(provider_id, subject)`; the `sub` claim is the identity. An existing
  user is matched by email only when the provider asserts
  `email_verified=true`; an unverified address is never linked, whatever the
  provider setting says (`require_email_verified` additionally refuses
  sign-ins of new people with unverified addresses). `email_verified` is
  honoured only when the configured email claim is the standard `email`;
  for any other claim (`upn`, `preferred_username`, ...) the address counts as
  verified only if the administrator set `trust_email` on the provider.
  Accounts that hold privileged permissions (`authz.PrivilegedPermissions`,
  which includes `groups.manage`) are never linked by email, not even through
  SCIM's trust, unless the address is verified **and** the administrator set
  `allow_privileged_linking` (off by default) on the provider; otherwise the
  sign-in fails with `privileged_account`. This stops a provider with
  attacker-chosen addresses from taking over an administrator. Disabled users cannot
  sign in. Invited users are activated by a verified-email match. Just-in-time
  provisioning is opt-in per provider, creates an active user without a
  password through a separate path, and never runs the first-user hook, so
  nobody becomes an administrator by signing in first. Admin cannot be the
  default role; a group mapping to Admin is an explicit decision of the
  administrator.
- **Role sync tracks its own grants.** `role_assignments` has no source
  column and other modules own it, so `sso_synced_roles` records which roles
  group mappings granted. At every sign-in missing mapped roles are added and
  tracked, and tracked roles that no longer apply are removed (unless another
  provider still grants them, or it would remove the last administrator). A
  role somebody assigned by hand is never tracked and so never removed.
  Changes go through `authz.Service`, so they are audited like any other.
- **MFA.** Sessions have `auth_method` `oidc` and a `mfa_verified` flag. If
  the ID token's `amr` contains `mfa`, `otp` or `hwk` the flag is set and the
  MFA policy of ADR-0012 is satisfied. Otherwise the policy applies exactly as
  for password sessions, except that anybody with an enrolled second factor
  gets the challenge whatever the policy says (as after a password): a user with a second factor gets the usual
  challenge, completed with `POST /api/v1/auth/mfa/verify` (the challenge
  travels in the URL fragment of `/login`, which browsers never send to a
  server; the resulting session is still `oidc`), and a user without one gets
  an enrolment-only session until they enrol, which sets the flag.
- **Enforcement and break-glass.** `sso.enforce` and `sso.break_glass_emails`
  are rows of `auth_settings`. When enforced, password login, invite
  acceptance and passkey sign-in are refused with `403 sso_enforced` before
  any credential is checked (so the answer does not depend on the account),
  except for the listed local accounts; each use of an exception is audited as
  `auth.sso.break_glass`. Enforcing needs at least one enabled provider.
- **Failures are generic to the browser, specific in the audit log.** The
  browser is redirected to `/login?ssoError=<code>` with one of a few codes;
  the audit log records the provider and a reason code. Tokens, codes,
  secrets and claims are never logged or audited.
- **Layout.** A new package `internal/sso` owns providers and the flow; it
  uses `internal/auth` (sessions, MFA, users) and `internal/authz` (roles)
  through small exported methods (`SignInExternal`, `ProvisionExternalUser`),
  so session creation and the MFA policy stay in one place.

## Consequences

- People without a password cannot confirm a password to remove a second
  factor; an administrator resets their MFA (`users.manage`).
- Discovery documents are cached for ten minutes; changing a provider clears
  the cache.
- There is no logout at the provider (single logout) and no refresh of
  group membership between sign-ins: roles follow groups at the next sign-in.
- SAML and SCIM are separate work.
