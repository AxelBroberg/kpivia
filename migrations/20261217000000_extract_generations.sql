-- Extract generations (issue #133, ADR-0010). A generation is one immutable
-- DuckDB file holding a copy of source data. It is built in staging, promoted
-- by moving the serving pointer (the unique promoted row per extract), retired
-- when a newer one is promoted, and destroyed after a grace period: the
-- wrapped data key is deleted first (cryptographic erasure), then the file.
-- extract_id gets a foreign key to the definitions table with issue #134.

-- +goose Up
CREATE TABLE extract_generations (
    id           uuid        PRIMARY KEY,
    extract_id   uuid        NOT NULL,
    state        text        NOT NULL CHECK (state IN ('staging', 'promoted', 'retired', 'destroyed')),
    file_name    text        NOT NULL CHECK (file_name ~ '^[0-9a-f-]{36}\.duckdb$'),
    -- How the file is protected: native (OpenSSL), mbedtls or volume (none).
    encryption   text        NOT NULL CHECK (encryption IN ('native', 'mbedtls', 'volume')),
    -- Data key wrapped by internal/crypto; NULL for volume encryption and
    -- once the generation is destroyed.
    wrapped_key  bytea,
    -- Reserved estimate while staging, actual file size afterwards.
    size_bytes   bigint      NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    row_count    bigint      NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    promoted_at  timestamptz,
    retired_at   timestamptz,
    destroy_after timestamptz,
    destroyed_at timestamptz
);
-- At most one generation serves each extract.
CREATE UNIQUE INDEX extract_generations_promoted_key ON extract_generations (extract_id) WHERE state = 'promoted';
CREATE INDEX extract_generations_extract_idx ON extract_generations (extract_id, created_at DESC);
CREATE INDEX extract_generations_due_idx ON extract_generations (destroy_after) WHERE state = 'retired';

-- +goose Down
DROP TABLE extract_generations;
