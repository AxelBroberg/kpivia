-- Role-based access control and resource grants (issue #14). See
-- internal/authz.
--
-- Principals are users (table owned by the identity module) and groups.
-- Foreign keys to users(id) are added by a later migration once that table
-- exists; until then the authz service removes a principal's rows itself.

-- +goose Up
CREATE TABLE roles (
    id          uuid        PRIMARY KEY,
    -- Stable identifier used in code and APIs, for example "admin".
    key         text        NOT NULL UNIQUE CHECK (key ~ '^[a-z][a-z0-9_]{1,62}$'),
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    -- Built-in roles take their permissions from code (internal/authz), so
    -- new permissions reach them on upgrade; their permissions column is
    -- empty. Custom roles store theirs here.
    built_in    boolean     NOT NULL DEFAULT false,
    permissions text[]      NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE roles IS 'Built-in and custom roles; see internal/authz.';

INSERT INTO roles (id, key, name, description, built_in) VALUES
    ('01940000-0000-7000-8000-000000000001', 'viewer',  'Viewer',  'Views dashboards and questions shared with them.', true),
    ('01940000-0000-7000-8000-000000000002', 'analyst', 'Analyst', 'Explores data with the query builder and creates content.', true),
    ('01940000-0000-7000-8000-000000000003', 'editor',  'Editor',  'Writes SQL and edits semantic models.', true),
    ('01940000-0000-7000-8000-000000000004', 'admin',   'Admin',   'Manages users, permissions, data sources and settings.', true),
    ('01940000-0000-7000-8000-000000000005', 'auditor', 'Auditor', 'Reads the audit log and user list; changes nothing.', true);

CREATE TABLE groups (
    id          uuid        PRIMARY KEY,
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX groups_name_key ON groups (lower(name));

CREATE TABLE group_members (
    group_id   uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);

CREATE INDEX group_members_user_idx ON group_members (user_id);

CREATE TABLE role_assignments (
    role_id        uuid        NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    principal_type text        NOT NULL CHECK (principal_type IN ('user', 'group')),
    principal_id   uuid        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, principal_type, principal_id)
);

CREATE INDEX role_assignments_principal_idx ON role_assignments (principal_type, principal_id);

-- Access to individual resources (collections, data sources, ...): the
-- highest level over the user's own and their groups' grants applies.
CREATE TABLE resource_grants (
    resource_type  text        NOT NULL CHECK (resource_type ~ '^[a-z][a-z0-9_]*$'),
    resource_id    uuid        NOT NULL,
    principal_type text        NOT NULL CHECK (principal_type IN ('user', 'group')),
    principal_id   uuid        NOT NULL,
    level          text        NOT NULL CHECK (level IN ('view', 'edit', 'manage')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_type, resource_id, principal_type, principal_id)
);

CREATE INDEX resource_grants_principal_idx ON resource_grants (principal_type, principal_id);

-- +goose Down
DROP TABLE resource_grants;
DROP TABLE role_assignments;
DROP TABLE group_members;
DROP TABLE groups;
DROP TABLE roles;
