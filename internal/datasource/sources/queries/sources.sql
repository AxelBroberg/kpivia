-- name: CreateSource :one
INSERT INTO data_sources (
    id, name, description, kind, host, port, database_name, username,
    tls_mode, tls_server_name, tls_ca_cert, tls_client_cert,
    options, ssh, limits, secrets, created_by
) VALUES (
    @id, @name, @description, @kind, @host, @port, @database_name, @username,
    @tls_mode, @tls_server_name, @tls_ca_cert, @tls_client_cert,
    @options, @ssh, @limits, @secrets, @created_by
)
RETURNING *;

-- name: GetSource :one
SELECT * FROM data_sources WHERE id = @id;

-- name: ListSources :many
SELECT * FROM data_sources ORDER BY lower(name), id;

-- name: UpdateSource :one
UPDATE data_sources SET
    name = @name, description = @description, host = @host, port = @port,
    database_name = @database_name, username = @username,
    tls_mode = @tls_mode, tls_server_name = @tls_server_name,
    tls_ca_cert = @tls_ca_cert, tls_client_cert = @tls_client_cert,
    options = @options, ssh = @ssh, limits = @limits, secrets = @secrets,
    version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: DeleteSource :execrows
DELETE FROM data_sources WHERE id = @id;

-- name: TouchSource :execrows
-- Bumps the version so every server process reopens the source.
UPDATE data_sources SET version = version + 1, updated_at = now() WHERE id = @id;
