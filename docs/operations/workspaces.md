# Workspaces

Workspaces divide one Kpivia installation into tenants, for example one per customer or business unit. People only see the users, groups, content, data sources, semantic models, history and alerts of their own workspace. PostgreSQL enforces this with row-level security, so a forgotten filter in application code cannot leak data across tenants. The design is in [ADR-0032](../adr/0032-workspaces.md).

## Turn it on

1. Connect the application as an ordinary database role, not a superuser and not a role with `BYPASSRLS`; see [Database](database.md). Row-level security does not apply to such roles.
2. Set `KPIVIA_WORKSPACES_ENABLED=true` and restart.
3. Open **Admin → Workspaces** and create a workspace per tenant. Existing people and content stay in the **Default** workspace.
4. Move people with **Move a person**. Their groups and content stay where they are, so create groups and content for a tenant while signed in as that tenant's administrator.

| Setting | Default | Meaning |
|---|---|---|
| `KPIVIA_WORKSPACES_ENABLED` | `false` | Confine each signed-in person to their workspace and allow workspaces to be created and assigned. |

With the setting off, nothing is confined and workspaces cannot be created, so a single-tenant installation is unaffected.

## Roles

- The permission `workspaces.manage` makes someone a platform administrator: they see every workspace and manage workspaces. The built-in **Admin** role holds it.
- A tenant administrator should get a custom role without `workspaces.manage`. The audit log is partitioned by workspace, so `audit.read` shows a tenant administrator only their own workspace's events. Instance settings (SSO, MFA policy, branding) are shared by every workspace, so `settings.manage` is never granted to a caller confined to a workspace, whatever their roles; only platform administrators change them.
- API tokens act in their owner's workspace.

## Limits

- Isolation covers users, groups, collections, content, data sources, semantic models and policies, query history, input tables, report subscriptions and alerts. Everything that hangs off these (group members, user attributes, model and content versions, catalogue and upload tables, extract definitions, report recipients and runs, alert recipients, states and events, input rows and history, metric follows, refresh jobs, API tokens and role assignments) carries the workspace of its parent, set by the database, so background jobs that write without a workspace still file rows in the right one, and a moved user's rows follow them. The audit log is filtered too: an event belongs to the workspace of the request that wrote it. The hash chain stays one chain; verification and export run for the whole platform.
- Not partitioned: roles, resource grants, policy versions, sessions and sign-in secrets (sessions, TOTP, passkeys, recovery codes, SSO identities, SCIM users), because sign-in runs before a workspace is known. Branding and SSO settings are instance-wide.
- Email addresses stay unique across the installation.
- Background jobs, sign-in and SCIM provisioning run for the whole platform.
- A workspace can only be deleted when it holds no users or content.

Every workspace change is written to the [audit log](audit.md) (`workspace.create`, `workspace.rename`, `workspace.delete`, `workspace.assign_user`).
