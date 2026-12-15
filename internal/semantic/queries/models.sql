-- name: LockModels :exec
-- Serialises writers: a model is only valid within the whole project, so
-- concurrent saves must not validate against each other's stale state.
SELECT pg_advisory_xact_lock(@lock_id::bigint);

-- name: ListModels :many
SELECT id, name, data_source, definition, version, created_by, updated_by, created_at, updated_at
FROM semantic_models
ORDER BY name;

-- name: GetModel :one
SELECT id, name, data_source, definition, version, created_by, updated_by, created_at, updated_at
FROM semantic_models
WHERE id = $1;

-- name: GetModelByName :one
SELECT id, name, data_source, definition, version, created_by, updated_by, created_at, updated_at
FROM semantic_models
WHERE name = $1;

-- name: InsertModel :one
INSERT INTO semantic_models (id, name, data_source, definition, created_by, updated_by)
VALUES (@id, @name, @data_source, @definition, @actor, @actor)
RETURNING id, name, data_source, definition, version, created_by, updated_by, created_at, updated_at;

-- name: UpdateModel :one
UPDATE semantic_models
SET name = @name, data_source = @data_source, definition = @definition,
    version = version + 1, updated_by = @actor, updated_at = now()
WHERE id = @id AND version = @expected_version
RETURNING id, name, data_source, definition, version, created_by, updated_by, created_at, updated_at;

-- name: DeleteModel :execrows
DELETE FROM semantic_models WHERE id = @id AND version = @expected_version;

-- name: InsertModelVersion :exec
INSERT INTO semantic_model_versions (model_id, version, definition, created_by)
VALUES (@model_id, @version, @definition, @actor);

-- name: ListModelVersions :many
SELECT model_id, version, definition, created_by, created_at
FROM semantic_model_versions
WHERE model_id = $1
ORDER BY version DESC;
