# ADR-0009: Content items, collections and versions

- Status: Accepted
- Date: 2026-12-16

## Context

Saved questions, and soon dashboards, need the same things: an owner, a place
in a folder tree, permissions, and a history users can diff and restore. Each
kind rebuilding these would drift apart, and permission checks that differ per
kind are how data leaks.

## Decision

- `internal/content` stores **collections** (nested folders) and a generic
  **content item** (`content_items`, with a `kind` such as `question`). The
  kind-specific part is a JSON `definition` checked by a per-kind validator
  when saved. Dashboards add a kind and a validator, not a new store.
- Access uses the existing `resource_grants`: resource type `collection`, or
  the item kind. A grant on a collection covers everything below it, items
  included. The creator gets `manage`. Items at the root belong to their
  creator (and admins): deny by default, nothing is public. Instance-wide
  `content.read` and `content.create` are still required by the API.
- Reading something one cannot view is a 404, not a 403, so names and
  existence do not leak. Editing something one can view but not edit is a 403
  and is audited.
- Every change of name, description or definition writes an immutable row to
  `content_versions` in the same transaction. Restore saves an old version as
  a new one (history is never rewritten). Updates carry the version they were
  based on (optimistic locking). Moving an item is audited but is not a
  version.
- A saved question stores the query and chart settings, never results.
  Running it uses the viewer's own data permissions and policies (ADR-0007),
  so sharing a question never shares data.
- Search (issue #41) filters by permission inside the SQL statement, from the
  same grants, so results never include something the caller could not open.

## Consequences

- Moving a collection can widen or narrow who sees its contents; it needs
  edit on the destination (manage to move to the root).
- Deleting requires an empty collection, so content is never lost silently.
- Version rows grow with every save; a retention setting can be added later.
