# GDPR toolkit

**Admin > Privacy (GDPR)** (`/admin/privacy`) needs the `privacy.manage`
permission (Admin). Every action is audited. Kpivia is run by you, the
controller; these tools help with your duties, they do not replace your own
records and processes. See also the [GDPR mapping](../compliance/gdpr.md).

## Personal data inventory

Lists each kind of personal data Kpivia stores: what, whose, where, why, a
suggested legal basis (you decide), retention, whether the data export includes
it, what erasure does, and how many records exist. The retention settings in
effect (audit retention, pseudonymisation, session and token lifetimes) are
shown below it with the environment variable that changes each.

API: `GET /api/v1/privacy/inventory`.

## Access and portability (Art. 15 and 20)

- An administrator chooses a person and downloads their export:
  `GET /api/v1/users/{userId}/data-export`.
- Anyone can download their own data from **Account**:
  `GET /api/v1/auth/data-export`.

The export is one JSON file: account, attributes, roles and groups, resource
grants, sessions and API token metadata (IP addresses, user agents), passkey
names, single sign-on links, content they created or last edited, query history
(including SQL), audit events they caused (with name, IP address and user
agent where not yet pseudonymised) and delivery recipient entries. Password
hashes, token hashes and authenticator secrets are left out. Each list stops at
10,000 rows and says so in `truncated`. Each export is audited as
`privacy.export`. Input table rows people typed are business data of the table
and are not in the export.

## Erasure (Art. 17)

`POST /api/v1/users/{userId}/erasure` with `{"confirmEmail": "<the account's email>"}`:

- deletes the account, sessions, tokens, second factors, group memberships,
  role assignments, grants, attributes, single sign-on links, subscriptions,
  alerts and follows;
- deletes their query history and recipient entries with their email address;
- erases their personal columns in every input table (see the
  [input table runbook](../compliance/gdpr.md));
- removes the name, IP address and user agent from their audit events
  (pseudonymisation). The events stay and the hash chain still verifies:
  `kpivia audit verify` reports them as pseudonymised;
- keeps content they authored; only their former user ID remains, which no
  longer identifies anyone;
- writes `privacy.erase` (who erased whom, counts, never personal data).

It cannot be undone. It needs the account's email address typed as
confirmation, a recent password confirmation when two-step verification is set
up, and permissions that cover the person's (you cannot erase someone more
privileged than you). It is refused for your own account and for the only
active administrator.

Not covered, because they are not about the Kpivia account: personal data in
your data sources (erase it at the source, then run the
[extract erasure hook](../compliance/gdpr.md) so extracts drop their copies),
and backups, which keep the data until they expire.

## RoPA and DPIA drafts

`GET /api/v1/privacy/templates/ropa` and `.../dpia` download Markdown drafts of
the record of processing activities (Art. 30) and an impact assessment
(Art. 35), filled in from the inventory and the retention settings. What only
you can answer says `TODO`. Static versions are in
[ropa-template.md](../compliance/ropa-template.md) and
[dpia-template.md](../compliance/dpia-template.md).
