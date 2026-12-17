# ADR-0032: Workspaces: tenant isolation with row-level security

- Status: Accepted
- Date: 2026-12-17

## Context

Agencies, holding companies and shared-service teams want one Kpivia installation for several teams or customers, with a hard guarantee that one group never sees another's people, content or data sources (issue #55). Doing this with application-level `WHERE workspace_id = ?` clauses means every present and future query must remember it. One missed clause is a cross-tenant leak.

## Decision

**Isolation is enforced by the database.** The core tables (users, groups, collections, content items, data sources, semantic models and policies, query history, input tables, report subscriptions and alerts) carry a `workspace_id` and PostgreSQL row-level security with `FORCE ROW LEVEL SECURITY`, so even the table owner is subject to it. One policy per table, `USING` and `WITH CHECK` on `kpivia_workspace_visible(workspace_id)`, compares the row with the session setting `kpivia.workspace_id`. `WITH CHECK` means a workspace cannot insert, or move a row into, another workspace. A missing setting means "no confinement", so an instance that never enables workspaces behaves as before: every row belongs to the fixed default workspace and `workspace_id` defaults to the current setting, or to the default workspace.

**The setting follows the request.** The connection pool (`internal/platform/database/workspace.go`) sets `kpivia.workspace_id` on a connection when it is handed out, from a context value. It remembers the value per connection and re-sends it only when it changes. A context without a workspace resets the setting, so a connection never carries one request's workspace into the next. The setting is not transaction-local, because it must hold across the many statements and transactions of one request, but it is re-applied at every acquire, which is the only place it can leak and is covered by a test that forces one connection to be reused across workspaces.

**Who is confined.** With `KPIVIA_WORKSPACES_ENABLED=true`, a middleware inside the authorisation middleware reads the signed-in user's workspace (cached for 30 seconds, invalidated on a move) and scopes the request. A caller that holds the new permission `workspaces.manage` is a platform administrator and is not confined; the built-in Admin role holds it. If the workspace cannot be determined the request fails with 500 rather than running unscoped. Background jobs, the login and session lookup and SCIM run unscoped by design: they act for the platform, and sign-in must find an account before its workspace is known.

**The database role matters.** Row-level security does not apply to superusers or roles with `BYPASSRLS`. The application must connect as an ordinary role (already recommended in `docs/operations/database.md`) and must not own the tables unless `FORCE` is used, which the migration does. The isolation tests run as a `NOBYPASSRLS` role for this reason.

## Alternatives considered

- *A schema or database per tenant.* Strong isolation, but migrations, pools and jobs multiply by the number of tenants, and cross-tenant platform administration becomes awkward.
- *Application-level filtering.* One missed predicate is a leak, and review cannot prove its absence.
- *`SET LOCAL` per transaction.* Safer against leakage, but most reads run outside an explicit transaction, and wrapping every statement would cost a round trip each.

## Consequences

- Isolation holds for the tables listed above and, since the follow-up migration, for the tables that hang off them (versions, recipients, runs, input rows, tokens, role assignments) and the audit log. Dependents take the workspace from their parent through `BEFORE INSERT` triggers, because background jobs write without a workspace, and follow a parent that moves through `AFTER UPDATE` triggers. The audit log has no foreign key to `workspaces`, so history outlives a deleted workspace. Authentication secrets, roles and resource grants are not partitioned.
- Unique constraints (for example user email, which sign-in needs to be global) stay instance-wide, so two workspaces cannot both have a user with the same email.
- Instance settings are shared. `settings.manage` is denied centrally to any caller confined to a workspace, so only platform administrators change SSO, MFA policy or branding. Per-workspace branding and settings are not provided.
- A user belongs to one workspace. Moving a person does not move their groups or content.
