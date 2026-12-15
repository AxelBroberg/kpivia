-- name: GetPolicies :one
SELECT definition, version, updated_by, updated_at FROM semantic_policies WHERE id = 1;

-- name: SavePolicies :one
-- Inserts the first version (expected_version 0) or replaces the current
-- one if it is still at expected_version; returns no row otherwise.
INSERT INTO semantic_policies AS p (id, definition, version, updated_by)
VALUES (1, @definition, 1, @actor)
ON CONFLICT (id) DO UPDATE
SET definition = EXCLUDED.definition, version = p.version + 1,
    updated_by = EXCLUDED.updated_by, updated_at = now()
WHERE p.version = @expected_version::integer AND @expected_version::integer > 0
RETURNING definition, version, updated_by, updated_at;

-- name: InsertPolicyVersion :exec
INSERT INTO semantic_policy_versions (version, definition, created_by)
VALUES (@version, @definition, @actor);

-- name: ListPolicyVersions :many
SELECT version, definition, created_by, created_at
FROM semantic_policy_versions
ORDER BY version DESC;
