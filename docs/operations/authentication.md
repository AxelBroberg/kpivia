# Sign-in and sessions

Kpivia has local accounts with passwords. Multi-factor authentication, single sign-on (OIDC) and API tokens build on the same sessions and are documented as they land.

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

## Email (SMTP)

| Variable | Default | Description |
|---|---|---|
| `KPIVIA_SMTP_HOST` | (unset) | SMTP server; unset disables email. |
| `KPIVIA_SMTP_PORT` | 587 | |
| `KPIVIA_SMTP_TLS` | `starttls` | `starttls` (required, connection fails without it), `tls` (implicit TLS, usually port 465) or `none` (only for a relay on localhost). |
| `KPIVIA_SMTP_USERNAME` / `KPIVIA_SMTP_PASSWORD` | (unset) | Credentials; `KPIVIA_SMTP_PASSWORD_FILE` reads the password from a file. |
| `KPIVIA_SMTP_FROM` | (unset) | Sender, for example `Kpivia <bi@example.com>`. Required with `KPIVIA_SMTP_HOST`. |

## Audit events

Sign-in successes and failures (`auth.login`), sign-out, setup, password changes and resets, session revocation, invites, user changes (`user.invite`, `user.update`, `user.disable`, `user.enable`), and API tokens and service accounts (`auth.token.create`, `auth.token.revoke`, `auth.service_account.create`, `auth.service_account.delete`, and `auth.token.use` at most hourly per token, with the token as actor) are recorded in the audit log. Events never contain passwords or tokens; the user's email is stored as the actor name, which the audit log pseudonymises on erasure.
