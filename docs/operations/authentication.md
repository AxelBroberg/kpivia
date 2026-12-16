# Sign-in and sessions

Kpivia has local accounts with passwords, optional multi-factor authentication (authenticator apps, passkeys and recovery codes), and API tokens. Single sign-on with OpenID Connect (OIDC) builds on the same sessions and MFA policy; see [Single sign-on](#single-sign-on-oidc).

## First run

When the database has no users, the web UI shows a setup form that creates the first user, who becomes an administrator. Setup is only possible while no user exists; concurrent attempts are serialised so exactly one succeeds. Do it right after installation, before exposing Kpivia to a network.

## Inviting users

Administrators invite people by email address and name. Kpivia creates the account in the `invited` state and a single-use link valid for 7 days, at which the person chooses their name and password. The link is emailed when SMTP is configured and is always shown once to the administrator, so it can also be passed on another way. The token is in the URL fragment (`/invite#token=...`), so it is not sent to the server when the page loads and does not appear in proxy logs.

Links need `KPIVIA_PUBLIC_URL`, the address people use to reach Kpivia, for example `https://bi.example.com`.

## Passwords

- Hashed with Argon2id (OWASP parameters: 19 MiB, 2 iterations, 1 lane), never stored or logged in clear. Hashes are upgraded automatically at sign-in if the parameters are raised.
- Policy following NIST SP 800-63B: at least `KPIVIA_AUTH_PASSWORD_MIN_LENGTH` characters (default 12) and at most 256, no composition rules, no expiry. Kpivia rejects the ~47,000 most common passwords (built in), trivial sequences, and passwords that are mostly the user's name or email.
- Breached-password check, off by default because it contacts a third party:
  - `KPIVIA_AUTH_HIBP=true` checks new passwords against Have I Been Pwned with k-anonymity: only the first 5 characters of the password's SHA-1 leave the server, and responses are padded. If the service cannot be reached the password is accepted and a warning is logged.
  - `KPIVIA_AUTH_BREACHED_PASSWORDS_FILE` checks against a local copy of the Pwned Passwords SHA-1 list (ordered by hash, as produced by the official downloader), so nothing leaves the host. It takes precedence over `KPIVIA_AUTH_HIBP`.
- Forgotten passwords: the sign-in page sends a reset link valid for one hour when SMTP is configured; the answer is the same whether or not the address has an account. Without SMTP, an administrator creates a reset link for the user. Resetting a password ends all of the user's sessions.

## Brute-force protection

- Every failed sign-in counts against the account. After `KPIVIA_AUTH_LOCKOUT_THRESHOLD` failures (default 5) the account is locked for 30 seconds, doubling with each further failure up to one hour. A successful sign-in resets the count. While locked, even the right password is refused.
- Sign-in, setup, reset and invite requests are also rate-limited per client IP address (in memory, per replica).
- Error messages and response times do not reveal whether an account exists, is locked or disabled.

Behind a reverse proxy, set `KPIVIA_HTTP_TRUSTED_PROXIES` to the proxy's addresses (CIDRs) so that Kpivia sees the real client IP from `X-Forwarded-For`; otherwise all clients share the proxy's address for rate limiting and the audit log.

## Sessions

- Server-side sessions identified by a random 256-bit token in a cookie named `__Host-kpivia_session` (`HttpOnly`, `Secure`, `SameSite=Lax`, path `/`, no domain). Only the token's SHA-256 is stored.
- Sessions end after `KPIVIA_AUTH_SESSION_IDLE_TIMEOUT` of inactivity (default 30 minutes) and at the latest `KPIVIA_AUTH_SESSION_MAX_AGE` after sign-in (default 12 hours), following OWASP ASVS level 2. Expired sessions are purged every 10 minutes.
- Every sign-in creates a new session (no session fixation). Changing the password ends all other sessions; "sign out everywhere" ends all of them; disabling a user ends theirs.
- Users can list their sessions (time, IP address, browser) and end any of them.
- CSRF: cross-site `POST`/`PUT`/`PATCH`/`DELETE` requests are refused based on the browser's `Sec-Fetch-Site` and `Origin` headers, and unsafe requests made with a session must also carry the session's CSRF token in the `X-CSRF-Token` header.

Because the cookie is `Secure`, browsers only keep it over HTTPS, with one exception: `http://localhost` and `http://127.0.0.1` (the docker compose default) work in current Chrome, Edge and Firefox. Any other address needs HTTPS, for example a TLS-terminating reverse proxy, and `KPIVIA_PUBLIC_URL` set to its `https://` URL.

For local development over plain HTTP, set `KPIVIA_AUTH_COOKIE_SECURE=false` (`make dev` does); the cookie is then called `kpivia_session`. Never do this in production.

## API tokens and service accounts

Scripts and integrations authenticate with API tokens sent as `Authorization: Bearer kpv_…`.

- **Personal tokens** act as the user who created them (Account → API tokens, or `POST /api/v1/tokens`). **Service accounts** are non-human identities for integrations: they cannot sign in, get roles like users, and act only through their tokens (Admin → Service accounts, needs `tokens.manage`).
- A token can be limited to a set of permissions (`scopes`). Scopes only narrow what the owner may do; they never add permissions.
- Every token expires: by default after `KPIVIA_AUTH_TOKEN_DEFAULT_LIFETIME` (90 days), at most after `KPIVIA_AUTH_TOKEN_MAX_LIFETIME` (365 days).
- The token is shown once. Kpivia stores only its SHA-256 and its first 12 characters (to recognise it in lists). Tokens start with `kpv_` so secret scanners can find leaked ones; revoke a leaked token at once.
- Only a browser session can create tokens, so a leaked token cannot mint more. Revoking a token, or disabling or deleting its owner, takes effect on the next request.
- A request with an invalid, expired or revoked token gets `401` with `WWW-Authenticate: Bearer error="invalid_token"`; it never falls back to a session cookie. Bearer requests need no CSRF token.
- Revoked and expired tokens are purged 90 days later.

## Multi-factor authentication

Users can add a second step to signing in. It is on their security page (Account → Security, `/account/security`).

### Authenticator app (TOTP)

- RFC 6238: HMAC-SHA-1, 6 digits, 30-second steps, one step of clock skew accepted either way. Any authenticator app works (Aegis, 2FAS, Google Authenticator, 1Password, ...).
- Setting up shows a QR code (drawn in the browser; nothing is sent to a third party) and the key for manual entry. Nothing is active until the user enters a valid code, so a half-finished setup never locks anyone out.
- Secrets are encrypted with the keys from `KPIVIA_ENCRYPTION_KEYS` (see [Encryption of stored secrets](encryption.md)); `kpivia keys rotate` re-wraps them. **Without encryption keys authenticator apps are unavailable** (passkeys still work), and users who already have one cannot sign in until keys are configured again: Kpivia never falls back to the password alone.
- Each code works once: Kpivia remembers the last accepted time step per user and refuses that step and older ones, so a code that was observed cannot be replayed.

### Passkeys (WebAuthn)

- Users register any number of passkeys (platform authenticators such as Touch ID, Windows Hello and phone passkeys, and security keys), name them, rename them and remove them. Passkeys are discoverable credentials, so they can also be used to sign in **without a password** (the sign-in page shows "Sign in with a passkey"). That sign-in requires user verification (PIN, biometrics or screen lock), so it counts as two factors and is not asked for a second step. A passkey can also be the second step after the password.
- Passkeys need `KPIVIA_PUBLIC_URL` set to the exact address people use (for example `https://bi.example.com`). The host becomes the WebAuthn relying party ID and the origin is the only one accepted. Changing the host later makes existing passkeys unusable. Browsers only allow WebAuthn on HTTPS or `localhost`.
- Browser support: all current versions of Chrome, Edge, Safari and Firefox on desktop and mobile. Browsers without WebAuthn only see the authenticator app and recovery code options; the passkey buttons are hidden.
- Only the credential's public key and signature counter are stored.

### Recovery codes

- When a user sets up their first second factor, Kpivia creates 10 recovery codes (80 bits each, shown as `XXXX-XXXX-XXXX-XXXX`) and shows them once, with copy and download buttons. Only their SHA-256 is stored.
- A recovery code replaces the second step at sign-in and works once. Using one is audited (`auth.mfa.recovery_used`).
- Users can generate a new set at any time (after confirming their password); that invalidates the old codes. Removing the last second factor deletes the codes.

### Signing in with MFA

1. The password is checked as usual. For a user with a second factor, Kpivia answers `200 {"mfaRequired": true, "methods": [...], "challengeToken": "..."}` and creates **no session**. The challenge is valid for 5 minutes and is stored in the database, so any replica can finish the sign-in.
2. The second step (`POST /api/v1/auth/mfa/verify`) takes an authenticator code, a recovery code or a passkey assertion. Only then is the session created (`authMethod` `mfa`).

Second-step failures behave like wrong passwords: one generic error for every cause (wrong or reused code, unknown or expired challenge, locked or disabled account), the same per-IP rate limit, and the same account lockout counter. Five failed attempts delete the challenge and, with the lockout threshold, lock the account. A correct password does not reset the counter; only a completed sign-in does, so the two steps cannot be guessed alternately. Codes are compared in constant time.

Sensitive changes (removing an authenticator app or passkey, new recovery codes) need the password to have been confirmed in the last 10 minutes: the page asks for it when needed (`POST /api/v1/auth/reauthenticate`, answer `403 reauth_required` otherwise).

### Policy: requiring MFA

Administrators with `settings.manage` choose the policy under Admin → Security settings (`GET`/`PUT /api/v1/settings/mfa`, setting `mfa.required`):

| Value           | Who must use a second factor                                                                                                                    |
| --------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `off` (default) | Nobody; users may opt in.                                                                                                                       |
| `privileged`    | Users who hold a role (directly or through a group) with `users.manage`, `groups.manage`, `roles.manage`, `settings.manage` or `tokens.manage`. |
| `all`           | Every person (service accounts have no password and are not affected).                                                                          |

Users who must enrol but have not get a **restricted session**: they can sign in, but every API operation except the enrolment ones (their session, security status, authenticator app and passkey setup, password confirmation) answers `403` with code `mfa_enrolment_required`, and the web UI sends them to `/account/security`. As soon as they finish enrolling, the same session is released. Users who signed in with a passkey, or with the second step, are never restricted. A policy change applies to existing sessions within a few seconds, and is audited (`auth.settings.update`, with the old and new value).

API tokens are not subject to the policy: they are created from a full browser session, are limited by their scopes and lifetime, and are meant for scripts. Treat token creation as a privileged action when you require MFA for administrators.

### When someone loses their device

1. **The user has recovery codes:** sign in with a recovery code, then remove the lost authenticator app or passkey and set up a new one (Account → Security).
2. **Another administrator** (permission `users.manage`) opens Admin → Users → ⋯ → "Reset two-step verification". This removes the user's authenticator app, passkeys and recovery codes and signs them out everywhere. The user signs in with their password and sets up again, which the policy may force. The reset is audited (`auth.mfa.reset`). You cannot reset your own.
3. **The only administrator lost everything:** use the operator command on a host that has `KPIVIA_DATABASE_URL`:

   ```sh
   kpivia users reset-mfa --email admin@example.com
   ```

   It removes the person's authenticator app, passkeys and recovery codes and signs them out everywhere, then prints a short confirmation. The person signs in with their password and sets up a new factor. Use it only when an administrator is locked out and no other administrator can do step 2. It refuses unknown addresses and service accounts (exit status 1). The reset is audited as `auth.mfa.reset` with the system as actor. If the lockout is the problem rather than the factor, wait for it to expire (at most one hour). Keep recovery codes somewhere other than the device that holds the authenticator app.

## Single sign-on (OIDC)

Kpivia signs people in with any OpenID Connect provider through the
authorisation code flow with PKCE, `state` and `nonce`. Providers are managed
in the web UI (Admin, Single sign-on, needs `settings.manage`) or through
`/api/v1/settings/sso/providers`; no restart is needed.

Requirements on the server:

- `KPIVIA_PUBLIC_URL` is set (the redirect URI derives from it). Without it,
  SSO is unavailable and the admin page says so.
- Encryption keys are configured (`docs/operations/encryption.md`): the client
  secret is stored encrypted and is never shown again (`secretSet: true`).
- Kpivia can reach the provider's issuer URL over `https`. Plain `http` works
  only for `localhost`, `127.0.0.1` and `::1`, and only when those are
  allowed as described under [Network access to the identity provider](#network-access-to-the-identity-provider).
  Requests have timeouts, and responses are limited to 1 MiB.

### Network access to the identity provider

Everything Kpivia fetches from an identity provider (OIDC discovery, key
sets, token and userinfo endpoints, SAML metadata, including every endpoint
named in a discovery document and every redirect) goes through an egress
filter, so that an administrator who can enter a URL cannot make the server
probe your internal network. By default these addresses are refused:
loopback (`127.0.0.0/8`, `::1`), private ranges (RFC 1918 `10.0.0.0/8`,
`172.16.0.0/12`, `192.168.0.0/16`, carrier-grade NAT `100.64.0.0/10`, unique
local `fc00::/7`), link-local (including the cloud metadata address
`169.254.169.254`) and multicast. The address is resolved once and the checked
address is the one dialled (no DNS rebinding); a name that resolves to any
refused address is refused.

An identity provider inside your network, such as an internal Keycloak or
ADFS, needs an explicit opt-in:

| Variable                  | Default | Meaning                                                                                                                                                                                                                                                          |
| ------------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_SSO_EGRESS_ALLOW` | unset   | Comma-separated CIDRs or IPs that identity provider traffic may reach although they are private, for example `10.20.0.0/16` or `10.20.0.5`. Same convention as `KPIVIA_DELIVERY_EGRESS_ALLOW`. Link-local and metadata addresses stay refused whatever is listed |

List the narrowest range that contains your provider; `127.0.0.0/8` is only
needed for a provider on the same host. A blocked address looks to the admin
like any other unreachable address (code `unreachable`, "check the address,
TLS certificate and network access from Kpivia"), so the form cannot be used to
tell which internal addresses exist. If a provider that worked before the
upgrade now reports `unreachable`, check whether it is on a private address.

### Setting up a provider

1. At the provider, register a confidential OIDC client ("web application")
   with the **redirect URI** `<KPIVIA_PUBLIC_URL>/api/v1/auth/sso/callback`
   (shown in Admin, Single sign-on). Kpivia uses PKCE with `S256`.
2. In Kpivia add the provider: name (shown on the button), issuer URL, client
   ID and secret, and scopes (`openid email profile` by default; add the groups
   scope your provider needs). **Test discovery** before saving.
3. Decide whether people without an account may sign in (**just-in-time
   provisioning**) and which role they get. Admin cannot be the default role.

Provider notes (the issuer URL is the address whose
`/.well-known/openid-configuration` lists the endpoints):

| Provider           | Issuer URL                                                                            | Groups                                                                                                                                                                                                                            |
| ------------------ | ------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Keycloak           | `https://<host>/realms/<realm>`                                                       | Add a "Group Membership" mapper to the client (claim `groups`, full path off), or use claim `realm_access.roles` for realm roles                                                                                                  |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant-id>/v2.0`                                  | Enable group claims in the app's token configuration (ID tokens). The claim holds group object IDs; map those. Large tenants overflow into a link instead of a list, so assign groups to the app or use app roles (claim `roles`) |
| Okta               | `https://<org>.okta.com` (or a custom authorisation server such as `/oauth2/default`) | Add a groups claim to the ID token (for example matching `.*`) and set the claim name `groups`                                                                                                                                    |
| Google Workspace   | `https://accounts.google.com`                                                         | Google sends no groups; use default role and manual role assignment, or put people in roles by hand                                                                                                                               |

### How people are matched

- A person is identified by the provider and the `sub` claim. After the first
  sign-in only that link counts, so a changed email does not matter.
- At the first sign-in, an existing Kpivia user is matched by **email, only if
  the provider says the address is verified** (`email_verified: true`). An
  unverified address is never linked, and the sign-in fails with "email not
  verified". Providers that do not send `email_verified` cannot link existing
  accounts; a new account can still be created when the provider setting
  _Require a verified email address_ is off.
- `email_verified` only counts when the provider's email claim is the standard
  `email`. If you configure another claim (for example `upn`), turn on _The
  provider verifies the email claim_ for linking by email to work.
- **Administrator accounts are never linked by email automatically.** An
  account that holds `users.manage`, `groups.manage`, `roles.manage`,
  `settings.manage` or `tokens.manage` (directly or through a group) fails
  with `privileged_account`, even with a verified address and when SCIM
  provisioned it. To link one, turn on _Allow linking administrator accounts
  by email_ on the provider, let that administrator sign in once, and turn it
  off again. The address must still be verified (or trusted, for SAML).
- Invited users who have not accepted yet are activated by a verified match.
- Disabled users cannot sign in.
- Just-in-time provisioning is off by default, per provider. It creates an
  active user without a password. The first-run administrator rule never
  applies to them: nobody becomes an administrator by signing in first.

### Group to role mappings

For each provider, map values of the groups claim to roles (the claim name is
configurable; `realm_access.roles` style paths reach nested claims). At every
sign-in Kpivia grants the roles of the person's groups and removes roles it
granted earlier that no longer apply. Roles assigned by hand in Kpivia are
never removed, also not when a mapping would grant the same role. Role changes
are audited. Removal of the last administrator is refused; the role stays
until another administrator exists.

Mapping a group to Admin is possible; treat that group like the admin role.

### MFA with SSO

Sessions from SSO show `oidc` as the sign-in method. If the provider's ID token
has an `amr` claim containing `mfa`, `otp` or `hwk`, Kpivia treats MFA as done.
Otherwise the instance's MFA policy applies as for passwords: users with an
authenticator app or passkey are asked for it after the redirect, and users
without one must set one up before doing anything else. Configure the provider
to require MFA and send `amr` if you want to rely on it instead.

### Requiring SSO and break-glass accounts

Turn on **Require single sign-on** (`PUT /api/v1/settings/sso`, setting
`sso.enforce`) to refuse password sign-in, invite acceptance and passkey
sign-in with `403 sso_enforced` for everyone. The refusal does not depend on
whether the account exists. Needs at least one enabled provider.

Always keep **break-glass accounts**: the email addresses in
`sso.break_glass_emails` (at most 20) are exempt and sign in with their local
password, so an outage or misconfiguration at the identity provider cannot lock
you out. Use local administrators with strong passwords and MFA. Every
break-glass sign-in is audited as `auth.sso.break_glass`; alert on it. The
sign-in page shows the SSO buttons and hides the password form behind "Local
administrator sign-in".

If you are locked out with enforcement on and no working break-glass account,
turn it off in the database:
`UPDATE auth_settings SET value = 'false' WHERE key = 'sso.enforce';`
(settings are cached for a few seconds).

### Troubleshooting

The browser only sees a generic message; the audit log has the reason (event
`auth.sso.login`, outcome `failure`, `details.reason`):

| Message / reason               | Usual cause                                                                                                                                                                                 |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `sso_unavailable`              | Provider disabled or deleted, discovery failed, or `KPIVIA_PUBLIC_URL` or encryption keys missing. Use **Test connection**                                                                  |
| `invalid_state`                | Login expired (ten minutes), started in another browser, cookies blocked, or the callback was opened twice                                                                                  |
| `exchange_failed`              | Wrong client secret, redirect URI not registered exactly, provider unreachable from Kpivia                                                                                                  |
| `token_invalid`                | Wrong audience (client ID), issuer mismatch (compare the issuer URL with the `iss` claim, including a trailing slash), expired or unsigned token, clock skew, unsupported signing algorithm |
| `no_email`, `email_unverified` | The provider omits `email` (add the `email` scope) or does not verify it                                                                                                                    |
| `no_account`                   | Provisioning is off and nobody matches the verified email                                                                                                                                   |
| `privileged_account`           | The matching account holds administrative permissions and the provider does not allow linking those by email (see above)                                                                    |
| `account_disabled`             | The Kpivia user is disabled                                                                                                                                                                 |
| `idp_error`                    | The provider refused (user denied, policy). Its details are not shown to the user                                                                                                           |

Kpivia logs no tokens, codes, secrets or claims. If the provider sits in a
private network, set `KPIVIA_SSO_EGRESS_ALLOW` (see above); only link-local
and metadata addresses are refused regardless.

### Upgrade notes

- **Identity providers on private addresses.** OIDC and SAML fetches now refuse loopback, private and carrier-grade-NAT addresses by default. List the ranges of an on-premises identity provider in `KPIVIA_SSO_EGRESS_ALLOW` (for example `10.20.0.0/16`); until then its provider reports `unreachable`. See [Network access to the identity provider](#network-access-to-the-identity-provider).
- **SCIM token expiry.** SCIM tokens now expire (default 365 days, at most 730). Tokens created earlier expire 365 days after the upgrade; rotate them on the SCIM page and paste the new token into the identity provider before then. See [SCIM provisioning](scim.md).
- **Administrators and SSO email linking.** An existing administrator account is linked by email only if the provider's "Allow linking administrator accounts by email" setting is on.
- **MFA recovery.** If the only administrator loses their second factor, use `kpivia users reset-mfa --email <address>` on the server.

## Audit events

`auth.sso.login` (success and failure, with provider and reason),
`auth.sso.link`, `auth.sso.provision`, `auth.sso.roles.sync` (added and removed
roles), `auth.sso.break_glass`, `auth.sso.provider.create|update|delete`,
`auth.settings.update` (enforcement; SAML sign-ins use the same events with
`details.method = "saml"`), and the usual `role.assign` and
`role.unassign` for synchronised roles. See also
[ADR-0016](../adr/0016-oidc-sso.md).

## Single sign-on (SAML 2.0)

Kpivia is a SAML 2.0 service provider (SP-initiated Web Browser SSO: HTTP-Redirect
AuthnRequest out, HTTP-POST response in). Providers are managed in the web UI
(Admin, SAML single sign-on, needs `settings.manage`) or through
`/api/v1/settings/saml/providers`. SAML shares everything else with OIDC:
account matching, just-in-time provisioning, group to role mappings,
[requiring SSO and break-glass accounts](#requiring-sso-and-break-glass-accounts),
and the audit events. See [ADR-0021](../adr/0020-saml-sso.md).

Requirements: `KPIVIA_PUBLIC_URL` is set (the SP entity ID and ACS URL derive
from it; SAML needs no encryption keys because it stores no secret), and the
browser can reach the identity provider. Not supported: encrypted assertions,
single logout, IdP-initiated sign-in. Signed assertions (or a signed response)
are mandatory; SHA-1 signatures are refused.

### What to give the identity provider

Admin, SAML single sign-on shows three values (the same for every provider):

| Value                      | Setting                                                                 |
| -------------------------- | ----------------------------------------------------------------------- |
| Entity ID (audience)       | `<KPIVIA_PUBLIC_URL>/api/v1/auth/saml/metadata`                         |
| ACS URL, HTTP-POST binding | `<KPIVIA_PUBLIC_URL>/api/v1/auth/saml/acs`                              |
| SP metadata                | `<KPIVIA_PUBLIC_URL>/api/v1/auth/saml/metadata` (publicly readable XML) |

Kpivia does not sign its requests, so the IdP needs no certificate from Kpivia.

### Adding a provider

1. Register Kpivia at the IdP first (below), then in Kpivia choose **Add SAML
   provider**.
2. **Import metadata** from the IdP's metadata URL (fetched by Kpivia over
   `https`, plain `http` only for localhost) or paste the XML. This fills in
   the entity ID, the HTTP-Redirect sign-in URL, the NameID format and the
   signing certificates. Nothing is saved until you press Save. Certificates
   and the entity ID are pinned when you save; Kpivia never reads the metadata
   again during a sign-in.
3. Choose **Create accounts at first sign-in** and the role for new accounts
   (never Admin) if people without an account may sign in.
4. Only if users cannot choose their own address at the IdP, turn on **The
   identity provider verifies email addresses**. Without it a sign-in is never
   linked to an existing account by email (the person gets "email not
   verified"); new accounts can still be created.
5. Set attribute names if the defaults do not fit. With none set, Kpivia uses
   the NameID (when its format is emailAddress or unspecified) and the usual
   names: `email`, `mail`, `emailaddress` and the Microsoft claim URIs for
   email; `displayName`, `name`, `cn` and given name plus surname for the name;
   `groups`, `memberOf`, `isMemberOf` and the Microsoft groups claim for groups.
   Names are matched against the attribute's `Name` and `FriendlyName`.

The person is identified by the provider and the NameID (or the configured
_subject attribute_, for example an object ID). Use a **persistent** NameID or a
subject attribute that never changes. Transient NameIDs are refused. Kpivia
asks the IdP for the NameID format you choose and refuses an assertion with a
different one.

### Microsoft Entra ID

1. Entra admin centre, Enterprise applications, New application, Create your
   own application, "Integrate any other application you don't find in the
   gallery (Non-gallery)". Single sign-on, SAML.
2. Basic SAML Configuration: _Identifier (Entity ID)_ is the Kpivia entity ID,
   _Reply URL (Assertion Consumer Service URL)_ is the ACS URL. Leave Sign-on
   URL and Relay State empty.
3. Attributes and claims: the default `emailaddress`, `name` and `givenname`/
   `surname` claims work without configuration. For a stable subject set
   _Unique User Identifier_ to `user.objectid` with format _Persistent_, or set
   the _Subject attribute_ in Kpivia to
   `http://schemas.microsoft.com/identity/claims/objectidentifier`. For groups,
   Add a group claim, "Groups assigned to the application", source attribute
   _Group ID_; the values are group object IDs, which are what you map to roles.
4. SAML Certificates: keep **Signing Option** at _Sign SAML assertion_ (or
   _response and assertion_) and SHA-256. Copy the **App Federation Metadata
   Url** into Kpivia's _Metadata URL_ and press Import.
5. Assign users and groups to the application in Entra.
6. Multi-factor: Entra reports it in `authnmethodsreferences`. Turn on _Trust
   the identity provider's multi-factor authentication_ only if a Conditional
   Access policy really requires MFA for this app.

The certificate Entra generates expires (default three years). See rotation
below.

### A generic identity provider (ADFS, Okta, Keycloak, Shibboleth, ...)

1. Create a SAML 2.0 application/relying party with the entity ID and ACS URL
   above, binding HTTP-POST for the response, **assertions signed** with
   RSA-SHA256 (or ECDSA), NameID format as you chose in Kpivia.
2. Release the attributes you want (email, name, groups) and note their exact
   names; enter them in Kpivia if they are not one of the defaults. Okta: add
   a _Group Attribute Statement_ named `groups`. Keycloak: client scope mappers
   "User Property" for `email` and "Group list" for `groups` (full group path
   off). ADFS: claim rule _Send LDAP Attributes as Claims_, outgoing claim
   types `E-Mail Address`, `Name` and `Token-Groups - Unqualified Names`, plus
   _Transform an Incoming Claim_ for the NameID.
3. Import its metadata URL or XML in Kpivia, review, save, and test the sign-in
   with an account that is not an administrator first.

### Certificate rotation

IdP signing certificates expire; an expired or unknown certificate makes every
sign-in fail with `token_invalid` (audit `detail: signature`). Rotate without
downtime:

1. Add the new certificate in Kpivia (open the provider, import the metadata
   again, or paste the PEM; the old certificate stays in the list) and save.
2. Switch the IdP to sign with the new certificate.
3. Remove the old certificate from the provider and save.

The provider list shows when the first certificate expires. A certificate that
is not valid yet can be added in advance; an expired one is refused.

### MFA with SAML

Sessions show `saml` as the sign-in method. The instance's MFA policy applies as
for passwords and OIDC: users with an authenticator app or passkey are asked
for it after the redirect, whatever the policy, users without one must enrol first
when the policy requires it. Only when _Trust
the identity provider's multi-factor authentication_ is on, an assertion whose
AuthnContext is `MobileTwoFactorContract`, `TimeSyncToken` or Microsoft's
`multipleauthn` (or whose `authnmethodsreferences` says `multipleauthn`, `mfa`,
`otp` or `hwk`) counts as the second factor. This is off by default: unlike
OIDC's `amr`, nothing but the administrator's decision says that the IdP's
claim means what you expect.

### Security properties

Kpivia accepts a response only if all of this holds, and records `reason`
`token_invalid` with a `detail` in the audit log otherwise:

| Check                                                                                                                                                                                                                    | `detail`                   |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------- |
| XML signature by one of the provider's configured certificates (the certificate inside the message is ignored), on the assertion or the response; the signed content is what is read (signature wrapping), SHA-1 refused | `signature`                |
| Issuer equals the configured IdP entity ID                                                                                                                                                                               | `issuer`                   |
| Audience equals the SP entity ID                                                                                                                                                                                         | `audience`                 |
| `Destination` and `Recipient` equal the ACS URL                                                                                                                                                                          | `destination`              |
| `InResponseTo` equals the request this browser started; IdP-initiated responses refused                                                                                                                                  | `in_response_to`           |
| Within `NotBefore`/`NotOnOrAfter` and recent (one minute of skew)                                                                                                                                                        | `expired`, `not_yet_valid` |
| Assertion ID not seen before (kept until it expires)                                                                                                                                                                     | `replay`                   |
| Well-formed XML without DOCTYPE or entities; sane NameID (no transient, no control characters)                                                                                                                           | `malformed`, `subject`     |
| IdP answered with a failure status (user cancelled)                                                                                                                                                                      | `status` (`idp_error`)     |

The pending login is one random value used as RelayState and in a
`SameSite=None; Secure; HttpOnly` cookie (a cross-site POST cannot carry `Lax`
cookies); it is consumed once and expires after ten minutes. The ACS accepts
cross-site POSTs by design and is exempt from the cross-origin and CSRF checks
that every other API endpoint has. Behind a TLS-terminating proxy keep
`KPIVIA_AUTH_COOKIE_SECURE=true` and `KPIVIA_PUBLIC_URL` on `https`.

### Troubleshooting

The browser sees the same codes as for OIDC (`?ssoError=`); the audit log
(`auth.sso.login`, failure, `details.method = saml`) has `reason` and `detail`:

| `detail`                   | Usual cause                                                                                                              |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `signature`                | Wrong, rotated or expired certificate; IdP signs nothing or with SHA-1; response modified by a proxy                     |
| `issuer`                   | Entity ID in Kpivia differs from the IdP's `Issuer` (Entra: `https://sts.windows.net/<tenant>/`; trailing slash matters) |
| `audience`                 | The IdP's identifier for Kpivia is not exactly the SP entity ID                                                          |
| `destination`              | The IdP's ACS URL is not exactly the ACS URL (scheme, host, path); `KPIVIA_PUBLIC_URL` differs from the address in use   |
| `in_response_to`           | IdP-initiated sign-in (not supported; start from Kpivia), or the IdP does not echo the request ID                        |
| `expired`, `not_yet_valid` | Clock skew between Kpivia and the IdP of more than a minute                                                              |
| `replay`                   | The browser submitted the same response twice                                                                            |
| `subject`                  | Transient NameID, or NameID format other than the configured one                                                         |
| `invalid_state` (reason)   | Login older than ten minutes, other browser, cookies blocked, or the SameSite=None cookie was dropped (check HTTPS)      |

Kpivia logs no assertions, attribute values or names; only the provider id and
the `detail` code.

## Email (SMTP)

| Variable                                        | Default    | Description                                                                                                                           |
| ----------------------------------------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_SMTP_HOST`                              | (unset)    | SMTP server; unset disables email.                                                                                                    |
| `KPIVIA_SMTP_PORT`                              | 587        |                                                                                                                                       |
| `KPIVIA_SMTP_TLS`                               | `starttls` | `starttls` (required, connection fails without it), `tls` (implicit TLS, usually port 465) or `none` (only for a relay on localhost). |
| `KPIVIA_SMTP_USERNAME` / `KPIVIA_SMTP_PASSWORD` | (unset)    | Credentials; `KPIVIA_SMTP_PASSWORD_FILE` reads the password from a file.                                                              |
| `KPIVIA_SMTP_FROM`                              | (unset)    | Sender, for example `Kpivia <bi@example.com>`. Required with `KPIVIA_SMTP_HOST`.                                                      |

## Audit events

Single sign-on events are listed in the [Single sign-on](#single-sign-on-oidc) section. Sign-in successes and failures (`auth.login`), multi-factor events (`auth.mfa.enrol`, `auth.mfa.verify` with outcome success or failure and the method, `auth.mfa.recovery_used`, `auth.mfa.recovery_regenerate`, `auth.mfa.remove`, `auth.mfa.reset`, `auth.passkey.add`, `auth.passkey.remove`, `auth.reauth`) and the MFA policy (`auth.settings.update`), sign-out, setup, password changes and resets, session revocation, invites, user changes (`user.invite`, `user.update`, `user.disable`, `user.enable`), and API tokens and service accounts (`auth.token.create`, `auth.token.revoke`, `auth.service_account.create`, `auth.service_account.delete`, and `auth.token.use` at most hourly per token, with the token as actor) are recorded in the audit log. Events never contain passwords, tokens, one-time codes, recovery codes, authenticator secrets or passkey material; the user's email is stored as the actor name, which the audit log pseudonymises on erasure.

To show dashboards inside SharePoint or Teams with the same single sign-on, see [Microsoft 365 embedding](microsoft-365.md).
