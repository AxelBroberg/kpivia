# Usage analytics and access reviews

**Admin > Usage and access review** (`/admin/governance`) needs the
`governance.read` permission, held by the Admin and Auditor roles. Both
reports are computed on demand from existing records; nothing extra is stored.

## Usage analytics

- People: active, disabled, never signed in, and how many signed in during the
  chosen period (7, 30, 90 or 365 days).
- Queries per UTC day (from query history), failures, how many people ran
  queries and the ten most active.
- Stale content: dashboards, questions and other items nobody has changed for
  180 days (`staleDays` in the API), oldest first. Opening an item is not
  tracked, so "stale" means unchanged, not unused.

API: `GET /api/v1/governance/usage?days=30&staleDays=180`.

## Access review (ISO 27001 A.5.18)

One row per account with status, last sign-in, whether a second factor is set
up, direct roles, groups, roles gained through groups and the number of grants
on single resources. Rows carry flags for the reviewer:

| Flag | Meaning |
|---|---|
| `never_signed_in` | An active person has never signed in. |
| `inactive` | No sign-in within the threshold (default 90 days). |
| `no_roles` | An active account has no role, directly or through a group. |
| `disabled_with_access` | A disabled account still holds roles or grants. |
| `admin_without_mfa` | An administrator has neither TOTP nor a passkey. |

Download the report as CSV from the page or with
`GET /api/v1/governance/access-review.csv`. Every download is recorded in the
audit log as `governance.access_review.export`; the download is refused if the
event cannot be recorded. Cells that a spreadsheet could read as formulas are
prefixed with an apostrophe.

A suggested routine: run the report each quarter, remove or disable every
flagged account that is no longer needed, keep the CSV with your review
records.
