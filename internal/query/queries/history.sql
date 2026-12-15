-- name: InsertHistory :exec
INSERT INTO query_history (
    id, principal, data_source_id, sql_text, sql_hash, status,
    row_count, truncated, duration_ms, error, started_at, cached
) VALUES (
    @id, @principal, @data_source_id, @sql_text, @sql_hash, @status,
    @row_count, @truncated, @duration_ms, @error, @started_at, @cached
);

-- name: ListHistory :many
SELECT * FROM query_history
WHERE principal = @principal
  AND (sqlc.narg(data_source_id)::uuid IS NULL OR data_source_id = sqlc.narg(data_source_id))
ORDER BY started_at DESC, id DESC
LIMIT @max_rows;
