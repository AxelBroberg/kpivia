-- Data sources (issues #19, #20, #27). Connection settings are stored in
-- plain columns; every secret (password, TLS client key, SSH credentials,
-- secret connector options) lives in one envelope-encrypted JSON document
-- in `secrets` (internal/crypto, AAD "datasource:<id>:secrets"), which
-- `kpivia keys rotate` re-wraps. The API never returns secrets.

-- +goose Up
CREATE TABLE data_sources (
    id              uuid        PRIMARY KEY,
    name            text        NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    description     text        NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    kind            text        NOT NULL,
    host            text        NOT NULL DEFAULT '',
    port            integer     NOT NULL DEFAULT 0 CHECK (port BETWEEN 0 AND 65535),
    database_name   text        NOT NULL DEFAULT '',
    username        text        NOT NULL DEFAULT '',
    tls_mode        text        NOT NULL DEFAULT 'verify-full'
                                CHECK (tls_mode IN ('disable', 'require', 'verify-ca', 'verify-full')),
    tls_server_name text        NOT NULL DEFAULT '',
    tls_ca_cert     text        NOT NULL DEFAULT '',
    tls_client_cert text        NOT NULL DEFAULT '',
    -- Non-secret connector options, {"key": "value"}.
    options         jsonb       NOT NULL DEFAULT '{}',
    -- SSH tunnel without credentials: {"host", "port", "user", "hostKey"}.
    ssh             jsonb,
    -- Limits overriding the defaults; durations in milliseconds.
    limits          jsonb       NOT NULL DEFAULT '{}',
    secrets         bytea,
    -- Incremented on every change, so open connection pools are replaced.
    version         integer     NOT NULL DEFAULT 1,
    created_by      text        NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX data_sources_name_key ON data_sources (lower(name));

-- +goose Down
DROP TABLE data_sources;
