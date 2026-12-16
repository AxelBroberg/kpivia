-- name: ListSubjectRoles :many
-- Roles assigned to the user directly or through one of their groups.
SELECT DISTINCT r.key, r.built_in, r.permissions
FROM roles r
JOIN role_assignments a ON a.role_id = r.id
WHERE (a.principal_type = 'user' AND a.principal_id = @user_id)
   OR (a.principal_type = 'group' AND a.principal_id IN (
        SELECT gm.group_id FROM group_members gm WHERE gm.user_id = @user_id));

-- name: ListResourceLevels :many
-- Grant levels the user holds, directly or through groups, on any of the
-- given resources (a resource and its ancestors).
SELECT g.level
FROM resource_grants g
WHERE g.resource_type = @resource_type
  AND g.resource_id = ANY (@resource_ids::uuid[])
  AND ((g.principal_type = 'user' AND g.principal_id = @user_id)
    OR (g.principal_type = 'group' AND g.principal_id IN (
        SELECT gm.group_id FROM group_members gm WHERE gm.user_id = @user_id)));

-- name: GetRoleByKey :one
SELECT id, key, name, description, built_in, permissions, created_at, updated_at
FROM roles
WHERE key = @key;

-- name: ListRoles :many
SELECT id, key, name, description, built_in, permissions, created_at, updated_at
FROM roles
ORDER BY built_in DESC, name;

-- name: CreateRole :exec
INSERT INTO roles (id, key, name, description, built_in, permissions)
VALUES (@id, @key, @name, @description, false, @permissions);

-- name: UpdateCustomRole :execrows
UPDATE roles
SET name = @name, description = @description, permissions = @permissions, updated_at = now()
WHERE key = @key AND NOT built_in;

-- name: DeleteCustomRole :execrows
DELETE FROM roles
WHERE key = @key AND NOT built_in;

-- name: AssignRole :execrows
INSERT INTO role_assignments (role_id, principal_type, principal_id)
VALUES (@role_id, @principal_type, @principal_id)
ON CONFLICT DO NOTHING;

-- name: UnassignRole :execrows
DELETE FROM role_assignments
WHERE role_id = @role_id AND principal_type = @principal_type AND principal_id = @principal_id;

-- name: CountAdminUsers :one
-- Active users holding the admin role directly or through a group. A
-- disabled administrator cannot sign in and so does not count.
SELECT count(DISTINCT u.user_id)::bigint
FROM (
    SELECT a.principal_id AS user_id
    FROM role_assignments a JOIN roles r ON r.id = a.role_id
    WHERE r.key = 'admin' AND a.principal_type = 'user'
    UNION
    SELECT gm.user_id
    FROM role_assignments a
    JOIN roles r ON r.id = a.role_id
    JOIN group_members gm ON gm.group_id = a.principal_id
    WHERE r.key = 'admin' AND a.principal_type = 'group'
) u
JOIN users ON users.id = u.user_id
WHERE users.status = 'active';

-- name: CreateGroup :exec
INSERT INTO groups (id, name, description, source, external_id)
VALUES (@id, @name, @description, @source, sqlc.narg('external_id'));

-- name: UpdateGroup :execrows
UPDATE groups SET name = @name, external_id = sqlc.narg('external_id'), updated_at = now() WHERE id = @id;

-- name: TouchGroup :exec
UPDATE groups SET updated_at = now() WHERE id = @id;

-- name: ListPrincipalRoles :many
-- Roles assigned to a user or group directly.
SELECT r.key, r.built_in, r.permissions
FROM roles r JOIN role_assignments a ON a.role_id = r.id
WHERE a.principal_type = @principal_type AND a.principal_id = @principal_id;

-- name: DeleteGroup :execrows
DELETE FROM groups WHERE id = @id;

-- name: DeletePrincipalAssignments :exec
DELETE FROM role_assignments WHERE principal_type = @principal_type AND principal_id = @principal_id;

-- name: DeletePrincipalGrants :exec
DELETE FROM resource_grants WHERE principal_type = @principal_type AND principal_id = @principal_id;

-- name: DeleteUserMemberships :exec
DELETE FROM group_members WHERE user_id = @user_id;

-- name: AddGroupMember :execrows
INSERT INTO group_members (group_id, user_id) VALUES (@group_id, @user_id)
ON CONFLICT DO NOTHING;

-- name: RemoveGroupMember :execrows
DELETE FROM group_members WHERE group_id = @group_id AND user_id = @user_id;

-- name: PutGrant :exec
INSERT INTO resource_grants (resource_type, resource_id, principal_type, principal_id, level)
VALUES (@resource_type, @resource_id, @principal_type, @principal_id, @level)
ON CONFLICT (resource_type, resource_id, principal_type, principal_id)
DO UPDATE SET level = EXCLUDED.level, updated_at = now();

-- name: DeleteGrant :execrows
DELETE FROM resource_grants
WHERE resource_type = @resource_type AND resource_id = @resource_id
  AND principal_type = @principal_type AND principal_id = @principal_id;

-- name: ListGroups :many
SELECT g.id, g.name, g.description,
       (SELECT count(*) FROM group_members m WHERE m.group_id = g.id)::bigint AS member_count
FROM groups g
ORDER BY lower(g.name);

-- name: GroupExists :one
SELECT EXISTS (SELECT 1 FROM groups WHERE id = @id);

-- name: ListGroupMembers :many
SELECT user_id FROM group_members WHERE group_id = @group_id ORDER BY created_at, user_id;

-- name: ListRoleAssignments :many
SELECT principal_type, principal_id
FROM role_assignments
WHERE role_id = @role_id
ORDER BY principal_type, created_at;

-- name: ListUserAttributes :many
SELECT key, "values" FROM user_attributes WHERE user_id = @user_id ORDER BY key;

-- name: DeleteUserAttributes :exec
DELETE FROM user_attributes WHERE user_id = @user_id;

-- name: InsertUserAttribute :exec
INSERT INTO user_attributes (user_id, key, "values") VALUES (@user_id, @key, @values::text[]);

-- name: UserExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = @id);

-- name: ListUserGroupNames :many
SELECT g.name FROM groups g JOIN group_members m ON m.group_id = g.id
WHERE m.user_id = @user_id ORDER BY g.name;

-- name: ListVisibleResources :many
-- Which of the given resources the user holds a grant on, directly or
-- through groups, with the grant's level.
SELECT g.resource_id, g.level
FROM resource_grants g
WHERE g.resource_type = @resource_type
  AND g.resource_id = ANY (@resource_ids::uuid[])
  AND ((g.principal_type = 'user' AND g.principal_id = @user_id)
    OR (g.principal_type = 'group' AND g.principal_id IN (
        SELECT gm.group_id FROM group_members gm WHERE gm.user_id = @user_id)));

-- name: ListResourceGrants :many
SELECT principal_type, principal_id, level
FROM resource_grants
WHERE resource_type = @resource_type AND resource_id = @resource_id
ORDER BY principal_type, principal_id;

-- name: DeleteResourceGrants :exec
DELETE FROM resource_grants WHERE resource_type = @resource_type AND resource_id = @resource_id;

-- name: SearchGroups :many
SELECT id, name FROM groups
WHERE name ILIKE '%' || @pattern::text || '%' ESCAPE '\'
ORDER BY lower(name), id
LIMIT @max_rows::int;
