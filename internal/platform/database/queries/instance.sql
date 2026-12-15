-- name: GetInstance :one
SELECT instance_id, created_at
FROM kpivia_instance
WHERE singleton;
