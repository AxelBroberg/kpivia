# ADR-0021: SAML 2.0 single sign-on

- Status: Accepted
- Date: 2026-12-16

## Context

Issue #54 asks for SAML 2.0 next to OpenID Connect (ADR-0016): many
enterprises (ADFS, Microsoft Entra ID enterprise apps, Shibboleth, older Okta
and Ping setups) offer only SAML. Kpivia acts as the service provider
(SP-initiated Web Browser SSO). Everything that makes OIDC safe to operate
must carry over: no unverified identity ever links to an existing user, JIT
provisioning is opt-in, groups map to roles, `sso.enforce` and break-glass
work, the MFA policy still applies, every security-relevant step is audited,
and nothing the identity provider sends reaches a log.

SAML is the protocol where hand-written verification goes wrong: XML
signature wrapping, comment injection into the NameID, entity expansion,
unsigned or foreign-signed assertions and replays are all real attacks.

## Decision

- **Library: `github.com/crewjam/saml` v0.6.3** (BSD-2-Clause) with
  `github.com/russellhaering/goxmldsig` v1.6.1 (Apache-2.0) and
  `github.com/beevik/etree`. Kpivia implements no XML-DSig and no
  canonicalisation. Chosen over `russellhaering/gosaml2`: crewjam/saml is the
  most used Go SAML library, its current release is actively hardened
  (response/assertion signature handling that reads only what the signature
  covers, an XML round-trip check, structural budgets, reference checks,
  replay-cache hook, SHA-1 rejection option, strict audience, recipient,
  destination and InResponseTo checks), it shares the same signature library,
  and it also provides metadata parsing and SP metadata generation, so only
  one SAML dependency is added. We use `ServiceProvider.ParseXMLResponse` (not
  its HTTP helpers or `samlsp`'s session middleware, which would bring a
  second session system), `MakeAuthenticationRequest`/`Redirect`, `Metadata`
  and `samlsp.ParseMetadata`. `govulncheck` could not reach the vulnerability
  database from the sandbox the feature was built in; CI's `security-ok` runs
  it, and OSV findings are to be fixed by upgrading, as for any dependency.
  The library has had signature-bypass advisories in the past (to our
  knowledge in 2022 and 2023, fixed in releases before v0.6.x); that is why the negative tests below exist and are part of
  the suite: an upgrade that regresses them fails CI.
- **Providers are a separate table** (`saml_providers`) rather than a
  generalised `oidc_providers`: the settings have almost nothing in common
  (certificates, attribute names, NameID format against client ID, secret,
  scopes, claims). What is shared is shared in code and schema: a registry
  table `sso_providers(id, kind)` which `sso_identities` and
  `sso_synced_roles` now reference (`ON DELETE CASCADE`; the migration
  back-fills the OIDC ids), and in Go `completeSignIn`, `resolveUser`
  (linking, provisioning), `syncRoles`, the `Failure` codes and audit events,
  which both protocols call with a small `policy` value. Audit events and
  `?ssoError=` codes are identical; failed SAML sign-ins add
  `details.detail` (signature, expired, audience, replay, ...) and
  `details.method = "saml"`. Sessions have `auth_method = saml`; the MFA
  challenge remembers the method so the session after the second factor is
  also a SAML one.
- **Trust is pinned configuration.** The signing certificates (up to ten, RSA
  of at least 2048 bits or ECDSA, not expired) and the IdP entity ID are
  stored per provider and are the only trust anchors: the certificate inside
  a message's `KeyInfo` must equal a configured one and is otherwise
  ignored. Several certificates give key rotation (add the new one, switch
  the IdP, remove the old one). Certificates are public, so nothing is
  encrypted and nothing is added to `app.EncryptedFields()`: SAML adds no
  stored secret. Metadata is only a convenience to fill the form (URL fetched
  with the same SSRF-guarded client as OIDC discovery, or pasted XML;
  `DOCTYPE` and `ENTITY` are rejected before parsing; 1 MiB limit); it is
  never fetched during a sign-in and its own signature is not verified, the
  administrator chooses the source. Importing adds certificates to the form,
  it does not replace them.
- **What is required of a response**: a valid XML signature on the assertion
  or the response (unsigned is refused), by a configured certificate,
  SHA-1 based signatures refused; the response and assertion issuer equal to
  the configured entity ID; the audience equal to Kpivia's SP entity ID;
  `Destination` and `Recipient` equal to Kpivia's ACS URL built from
  `KPIVIA_PUBLIC_URL` (never the request's Host header); `InResponseTo` equal
  to the ID of the AuthnRequest this browser's pending login holds (so
  unsolicited, IdP-initiated and cross-login responses are refused);
  `NotBefore`/`NotOnOrAfter` with one minute of clock skew; bearer subject
  confirmation; at most one assertion in an unsigned response; unknown
  conditions refused; the assertion ID recorded in `saml_seen_assertions`
  until it expires (replay refused even across different requests). The
  documents are limited in size and refused if they contain a document type
  declaration. Transient NameIDs and a NameID format different from the
  configured one are refused. A NameID is trimmed and control characters
  refuse the value; a comment inside the NameID cannot shorten it (tested).
- **Encrypted assertions, single logout, IdP-initiated sign-in and the
  Artifact binding are not supported.** Kpivia holds no SP decryption key
  (so there is no secret to store), the library refuses what it cannot
  decrypt, and signed assertions over TLS are the common baseline. Sign-out
  ends the Kpivia session only. AuthnRequests are not signed (the IdP needs
  no proof of origin: the ACS URL is registered there).
- **RelayState is a server-side state**: 32 random bytes, stored hashed
  together with the request ID and the return path (`saml_login_states`,
  ten minutes, consumed exactly once). The return path passes the same
  `SafeRedirect` as OIDC (same-site relative paths only); nothing in the
  response can choose where the browser goes.
- **The ACS is a cross-site POST, by design.** Two consequences, both
  deliberate and covered by tests:
  - `http.CrossOriginProtection` has an exception for exactly
    `POST /api/v1/auth/saml/acs`, and the auth middleware neither reads the
    session cookie nor demands a CSRF token there. What protects the endpoint
    instead is the signature, the single-use state and InResponseTo.
  - The cookie that binds the login to the browser (login CSRF: an attacker
    must not be able to push their own assertion into a victim's browser) is
    `SameSite=None; Secure; HttpOnly` (`__Host-kpivia_saml`), because browsers
    withhold `Lax` cookies on cross-site POSTs. With
    `KPIVIA_AUTH_COOKIE_SECURE=false` (plain-HTTP development only) no
    SameSite attribute is set. The cookie is cleared by every ACS request.
- **Email, names, groups, MFA.** SAML has no `email_verified`. Linking an
  existing account by email needs the per-provider flag *the identity
  provider verifies email addresses* (`trust_email`, off by default): without
  it an existing account is never linked (`email_unverified`), but a new
  person can still be provisioned if JIT is on. Accounts holding privileged
  permissions are additionally never linked by email unless the administrator
  set `allow_privileged_linking` (off by default; same rule and
  `privileged_account` failure as OIDC, see ADR-0016). Email comes from the
  configured attribute, then well-known names (`email`, `mail`, the Microsoft
  claim URIs, ...), then the NameID when its format is emailAddress or
  unspecified. The subject is the NameID, or a configured attribute (an
  object ID, for example). Groups come from the configured or well-known
  attribute and use the same mappings as OIDC (Admin is never a default
  role). The identity provider's multi-factor claim (a multi-factor
  `AuthnContextClassRef` or Entra's `authnmethodsreferences`) counts as the
  second factor only when the administrator turns on `trust_idp_mfa` (off by
  default; stricter than OIDC, which trusts `amr` unconditionally because it
  is inside the signed ID token it already verified). Otherwise the MFA
  policy applies exactly as for OIDC.
- **API and UI.** `/api/v1/auth/saml/metadata` (public, SP metadata with the
  entity ID `<public URL>/api/v1/auth/saml/metadata`, one for all providers),
  `/api/v1/auth/saml/{id}/start`, `/api/v1/auth/saml/acs`, and
  `settings.manage` endpoints under `/api/v1/settings/saml/` (providers CRUD,
  metadata import). The sign-in list returns a `kind` per provider. SAML works
  with `KPIVIA_PUBLIC_URL` alone (no encryption keys needed). The admin page
  is `/admin/saml`, lazy loaded.

## Consequences

- One more dependency tree (`crewjam/saml`, `goxmldsig`, `etree`, and
  `golang-jwt` through `samlsp` which we import only for metadata parsing).
  Updates arrive through Renovate like any dependency.
- Expired signing certificates stop sign-in; the admin page shows expiry and
  the audit log says `detail: signature`. Rotation needs the certificate list,
  not downtime.
- The registry table makes provider deletion a delete of one row; any future
  provider kind (for example LDAP) can use it.
- SAML-only deployments need no encryption keys, but `sso.enforce` requires an
  enabled provider of either kind.
- Not done: encrypted assertions, SLO, IdP-initiated SSO, signed
  AuthnRequests, SCIM interplay (separate work), a Keycloak SAML integration
  test (the in-process IdP in `internal/sso/samltest` covers the protocol).

## Verification

`internal/sso/saml_test.go` builds responses with its own XML and signing
code (`samltest.Build`, keys generated per test) and asserts refusal of:
unsigned, foreign key, tampered NameID/email/audience, signature wrapping
(four variants), wrong audience/issuer/destination/recipient, expired,
not-yet-valid, other or missing InResponseTo, replay, DOCTYPE and entity
expansion, comment injection, expired or weak certificates, and rotation with
two certificates. `internal/app/saml_integration_test.go` runs complete
sign-ins against an in-process IdP over HTTP with PostgreSQL: JIT, linking
rules, group sync, enforcement and break-glass, disabled providers, MFA
(trusted, untrusted, TOTP after the redirect), certificate rotation, state
handling, and that no assertion data reaches the audit log.
