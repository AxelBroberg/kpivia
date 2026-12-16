# Roles and permissions

Kpivia denies everything by default. Access comes from **roles** (instance-wide permissions) and **resource grants** (access to one collection, data source or other object). The code is in [`internal/authz`](../../internal/authz).

## Built-in roles

| Permission                                                                                                | Viewer | Analyst | Editor | Admin | Auditor |
| --------------------------------------------------------------------------------------------------------- | :----: | :-----: | :----: | :---: | :-----: |
| `content.read` open dashboards and questions (subject to collection grants)                               |   ✓    |    ✓    |   ✓    |   ✓   |         |
| `content.create` create dashboards, questions and collections                                             |        |    ✓    |   ✓    |   ✓   |         |
| `content.share` share content you manage and look up users and groups by name                             |        |         |   ✓    |   ✓   |         |
| `query.builder` query with the visual builder                                                             |        |    ✓    |   ✓    |   ✓   |         |
| `export.download` download results and exports                                                            |        |    ✓    |   ✓    |   ✓   |         |
| `datasources.read` see data sources and schemas                                                           |        |    ✓    |   ✓    |   ✓   |         |
| `query.sql` run native SQL                                                                                |        |         |   ✓    |   ✓   |         |
| `models.manage` edit semantic models and metrics                                                          |        |         |   ✓    |   ✓   |         |
| `datasources.manage`, `users.manage`, `groups.manage`, `roles.manage`, `tokens.manage`, `settings.manage` |        |         |        |   ✓   |         |
| `users.read` list users, groups and roles                                                                 |        |         |        |   ✓   |    ✓    |
| `audit.read` read and export the audit log                                                                |        |         |        |   ✓   |    ✓    |

Built-in roles take their permissions from the code, so a permission added in a new version reaches them on upgrade. Built-in roles cannot be edited or deleted; create **custom roles** with any combination of permissions instead. The Auditor role supports separation of duties: it can read the audit log and the user list but change nothing.

Roles are assigned to users or to **groups**; a user holds the union of their own and their groups' roles. Kpivia refuses any change that would leave no user with the Admin role, including disabling the last active administrator.

Delegating `users.manage`, `groups.manage`, `roles.manage` or `tokens.manage` does not let a holder take over a stronger account: to reset the password or two-step verification of, disable, sign out, issue tokens for, add to a group, or assign a role to something that holds privileged permissions, you must hold every permission it holds (Admins always do). Otherwise the API answers `403` with code `insufficient_privilege` and the attempt is audited.

API tokens may carry **scopes**: a scoped token can only use the permissions in its scopes that its owner also holds.

## Resource grants

Collections, data sources and similar objects are protected per object with three levels: **view**, **edit** (includes view) and **manage** (includes edit, plus delete and share). Grants go to users or groups. The highest level over the object and its parents (for example parent collections) applies. Admins can manage every object.

## Managing access

The API under `/api/v1/roles`, `/api/v1/groups` and `/api/v1/permissions` lists and changes roles, role assignments, groups and memberships (see `api/openapi.yaml`, tag `access`). Listing needs `users.read`; changes need `roles.manage` or `groups.manage`. Roles, memberships and grants can only name users and groups that exist (404 otherwise), and they are removed with the user or group. Disabling a user keeps them; their sessions end, so they can no longer act.

## How it is enforced

- Every API operation declares the permission it needs as `x-kpivia-permission` in [`api/openapi.yaml`](../../api/openapi.yaml): `public`, `authenticated` or a permission above. `make generate` fails if an operation declares none, and the server checks the declared permission before anything else of the operation runs, request body parsing included. A permission matrix test calls every operation anonymously, without the permission and with it.
- Service code checks resource levels itself (`authz.RequireResource`), so access does not depend on which handler is used.
- Denials of signed-in users and every change to roles, groups and grants are written to the [audit log](audit.md).

## User attributes

Administrators can give users attributes, for example `region = EU, US`, with `PUT /api/v1/users/{userId}/attributes` (`users.manage`). Row-level data policies compare query rows against them. Keys are lowercase letters, digits and underscores; a user has at most 50 attributes with 1 to 100 values each. The audit log records which keys changed, not the values. Administrators are not restricted by data policies unless they use an API token with scopes.

## Data source access

Data sources are protected per source (resource type `datasource`), on top of the role permissions:

| Grant on the source | With permission      | Allows                                                                                  |
| ------------------- | -------------------- | --------------------------------------------------------------------------------------- |
| view                | `datasources.read`   | See the source in lists and open it                                                     |
| view                | `query.sql`          | Run SQL against it, see its query history                                               |
| manage              | `datasources.manage` | Change, test and delete it; grant and revoke access (`/api/v1/datasources/{id}/access`) |

Whoever creates a source manages it. Admins can use every source. Sources without a grant are hidden from lists; asking for one directly returns 403, whether it exists or not. Deleting a source removes its grants. Access to individual schemas and tables is controlled through semantic models and data policies, not per table for raw SQL: give raw SQL access only to people who may read everything the source's credentials can read.
