# ADR-0036: Installable PWA and offline dashboard snapshots

- Status: Accepted
- Date: 2026-12-17

## Context

Dashboards must work on phones (#168) and be readable without a connection
(#169). Offline reading means data at rest on a device the instance does not
control, which is a confidentiality and GDPR question, not only a caching
one. The strict CSP (`default-src 'self'`, no inline scripts) stays.

## Decision

### Installable shell

- A web app manifest and a same-origin service worker (`/sw.js`, served
  `no-cache` so it updates with the binary) make the app installable.
- The worker caches **only the application shell**: the HTML shell, the
  content-hashed `/assets/*` files, the icon and the manifest. It never
  caches `/api/*`, health endpoints, non-GET requests or requests that carry
  an `Authorization` header, so credentials, cookies' effects and data are
  never stored by it. Navigations are network-first with the cached shell as
  the offline fallback.

### Offline snapshots (separate from the worker)

A snapshot is the rendered result of every card of one dashboard at one
point in time, always shown with its timestamp. It is stored by the page, not
the worker.

- **Opt-in per dashboard, by an admin.** Off by default, for every dashboard,
  and an instance switch (`KPIVIA_OFFLINE_SNAPSHOTS_ENABLED`, default false)
  turns the feature off completely. Authors cannot enable it from the
  dashboard definition; an admin does, through a dedicated endpoint, and the
  change is audited.
- **Policy-restricted dashboards are excluded by default.** A dashboard
  whose questions run on a model with row or column policies (ADR-0007) is
  not snapshotted unless the admin additionally allows it for that
  dashboard. The server reports `restricted` to the client; the client never
  decides.
- **Captured through the normal run paths**, as the signed-in viewer, so
  every policy applies at capture time. No new data path exists.
- **Encrypted at rest** in IndexedDB with AES-GCM and a non-extractable
  `CryptoKey` generated per sign-in. The key is bound to the session ID and
  stored beside the data only as an opaque key handle; script cannot export
  it.
- **Cleared** on sign-out (key and snapshots), when the session changes, and
  when a snapshot is older than the retention period (default 24 hours,
  `KPIVIA_OFFLINE_SNAPSHOT_RETENTION`, at most 7 days). Expiry is checked
  when the app opens and when a snapshot is read.
- **No credentials** are ever written: not by the worker, not in a snapshot.

### Residual risk (documented in `docs/security-compliance.md`)

Encryption with a key that sits on the same device protects against casual
reading and copied profile data, not against someone who controls the
unlocked device or the browser profile while the session is alive. Admins
should enable snapshots only for dashboards whose data they would accept on a
user's device. Under GDPR a snapshot with personal data is a further copy:
the retention limit and sign-out clearing are the erasure mechanism, and the
instance can't delete a copy from an offline device that never reconnects
until the retention period has passed.

## Consequences

- The shell opens offline everywhere; data is offline only where an admin
  said so.
- A new admin endpoint, a per-dashboard setting and audit events are needed
  (implemented separately from the shell).
- Desktop browsers without `crypto.subtle` or IndexedDB (private modes) fall
  back to no snapshots; nothing is stored unencrypted.
