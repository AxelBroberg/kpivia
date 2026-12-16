# Sign-in and sessions

Kpivia has local accounts with passwords, optional multi-factor authentication (authenticator apps, passkeys and recovery codes), and API tokens. Single sign-on (OIDC) builds on the same sessions and is documented when it lands.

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

| Value | Who must use a second factor |
|---|---|
| `off` (default) | Nobody; users may opt in. |
| `privileged` | Users who hold a role (directly or through a group) with `users.manage`, `roles.manage`, `settings.manage` or `tokens.manage`. |
| `all` | Every person (service accounts have no password and are not affected). |

Users who must enrol but have not get a **restricted session**: they can sign in, but every API operation except the enrolment ones (their session, security status, authenticator app and passkey setup, password confirmation) answers `403` with code `mfa_enrolment_required`, and the web UI sends them to `/account/security`. As soon as they finish enrolling, the same session is released. Users who signed in with a passkey, or with the second step, are never restricted. A policy change applies to existing sessions within a few seconds, and is audited (`auth.settings.update`, with the old and new value).

API tokens are not subject to the policy: they are created from a full browser session, are limited by their scopes and lifetime, and are meant for scripts. Treat token creation as a privileged action when you require MFA for administrators.

### When someone loses their device

1. **The user has recovery codes:** sign in with a recovery code, then remove the lost authenticator app or passkey and set up a new one (Account → Security).
2. **Another administrator** (permission `users.manage`) opens Admin → Users → ⋯ → "Reset two-step verification". This removes the user's authenticator app, passkeys and recovery codes and signs them out everywhere. The user signs in with their password and sets up again, which the policy may force. The reset is audited (`auth.mfa.reset`). You cannot reset your own.
3. **The only administrator lost everything:** with access to the database, remove the factors directly, then sign in with the password and set up a new factor. For example, with `psql`:

   ```sql
   BEGIN;
   DELETE FROM user_recovery_codes WHERE user_id = (SELECT id FROM users WHERE email = 'admin@example.com');
   DELETE FROM user_passkeys       WHERE user_id = (SELECT id FROM users WHERE email = 'admin@example.com');
   DELETE FROM user_totp           WHERE user_id = (SELECT id FROM users WHERE email = 'admin@example.com');
   DELETE FROM sessions            WHERE user_id = (SELECT id FROM users WHERE email = 'admin@example.com');
   COMMIT;
   ```

   This is not audited by Kpivia itself; record it in your own change log. If the lockout is the problem rather than the factor, wait for it to expire (at most one hour). Keep recovery codes somewhere other than the device that holds the authenticator app.

## Email (SMTP)

| Variable | Default | Description |
|---|---|---|
| `KPIVIA_SMTP_HOST` | (unset) | SMTP server; unset disables email. |
| `KPIVIA_SMTP_PORT` | 587 | |
| `KPIVIA_SMTP_TLS` | `starttls` | `starttls` (required, connection fails without it), `tls` (implicit TLS, usually port 465) or `none` (only for a relay on localhost). |
| `KPIVIA_SMTP_USERNAME` / `KPIVIA_SMTP_PASSWORD` | (unset) | Credentials; `KPIVIA_SMTP_PASSWORD_FILE` reads the password from a file. |
| `KPIVIA_SMTP_FROM` | (unset) | Sender, for example `Kpivia <bi@example.com>`. Required with `KPIVIA_SMTP_HOST`. |

## Audit events

Sign-in successes and failures (`auth.login`), multi-factor events (`auth.mfa.enrol`, `auth.mfa.verify` with outcome success or failure and the method, `auth.mfa.recovery_used`, `auth.mfa.recovery_regenerate`, `auth.mfa.remove`, `auth.mfa.reset`, `auth.passkey.add`, `auth.passkey.remove`, `auth.reauth`) and the MFA policy (`auth.settings.update`), sign-out, setup, password changes and resets, session revocation, invites, user changes (`user.invite`, `user.update`, `user.disable`, `user.enable`), and API tokens and service accounts (`auth.token.create`, `auth.token.revoke`, `auth.service_account.create`, `auth.service_account.delete`, and `auth.token.use` at most hourly per token, with the token as actor) are recorded in the audit log. Events never contain passwords, tokens, one-time codes, recovery codes, authenticator secrets or passkey material; the user's email is stored as the actor name, which the audit log pseudonymises on erasure.
