-- +goose Up
-- Workspaces: optional multi-tenancy inside one instance (issue #55).
-- Isolation is enforced by PostgreSQL row-level security, keyed on the
-- session setting kpivia.workspace_id that the connection pool sets from the
-- request context. When the setting is empty (background jobs, login lookup,
-- platform administrators) every row is visible, so a single-workspace
-- instance behaves exactly as before.

CREATE TABLE workspaces (
    id         uuid PRIMARY KEY,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    slug       text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
    created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO workspaces (id, name, slug)
VALUES ('00000000-0000-7000-8000-000000000001', 'Default', 'default');

-- +goose StatementBegin
CREATE FUNCTION kpivia_workspace_setting() RETURNS uuid
LANGUAGE sql STABLE AS $$
    SELECT nullif(current_setting('kpivia.workspace_id', true), '')::uuid
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION kpivia_workspace() RETURNS uuid
LANGUAGE sql STABLE AS $$
    SELECT coalesce(kpivia_workspace_setting(), '00000000-0000-7000-8000-000000000001'::uuid)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION kpivia_workspace_visible(w uuid) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT kpivia_workspace_setting() IS NULL OR kpivia_workspace_setting() = w
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'users', 'groups', 'collections', 'content_items', 'data_sources',
        'semantic_models', 'semantic_policies', 'query_history',
        'input_tables', 'report_subscriptions', 'alerts'
    ] LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN workspace_id uuid NOT NULL DEFAULT kpivia_workspace() REFERENCES workspaces(id)', t);
        EXECUTE format('CREATE INDEX %I ON %I (workspace_id)', t || '_workspace_idx', t);
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY workspace_isolation ON %I USING (kpivia_workspace_visible(workspace_id)) WITH CHECK (kpivia_workspace_visible(workspace_id))', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'users', 'groups', 'collections', 'content_items', 'data_sources',
        'semantic_models', 'semantic_policies', 'query_history',
        'input_tables', 'report_subscriptions', 'alerts'
    ] LOOP
        EXECUTE format('DROP POLICY workspace_isolation ON %I', t);
        EXECUTE format('ALTER TABLE %I NO FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I DROP COLUMN workspace_id', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
DROP FUNCTION kpivia_workspace_visible(uuid);
DROP FUNCTION kpivia_workspace();
DROP FUNCTION kpivia_workspace_setting();
DROP TABLE workspaces;
