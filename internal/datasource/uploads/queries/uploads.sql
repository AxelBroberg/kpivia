-- name: LockSource :exec
-- Serialises loads into one data source across server processes.
SELECT pg_advisory_xact_lock(hashtextextended('kpivia.uploads:' || sqlc.arg(source_key)::text, 0));

-- name: UpsertTable :one
INSERT INTO upload_tables (data_source_id, table_name, file_name, format, row_count, created_by, expires_at)
VALUES (@data_source_id, @table_name, @file_name, @format, @row_count, @created_by, sqlc.narg(expires_at))
ON CONFLICT (data_source_id, table_name) DO UPDATE
SET file_name = EXCLUDED.file_name, format = EXCLUDED.format, row_count = EXCLUDED.row_count,
    updated_at = now(), expires_at = EXCLUDED.expires_at
RETURNING *;

-- name: GetTable :one
SELECT * FROM upload_tables WHERE data_source_id = @data_source_id AND table_name = @table_name;

-- name: ListTables :many
SELECT * FROM upload_tables WHERE data_source_id = @data_source_id ORDER BY table_name;

-- name: DeleteTable :execrows
DELETE FROM upload_tables WHERE data_source_id = @data_source_id AND table_name = @table_name;

-- name: ListExpired :many
SELECT data_source_id, table_name FROM upload_tables
WHERE expires_at IS NOT NULL AND expires_at <= now()
ORDER BY data_source_id, table_name;
