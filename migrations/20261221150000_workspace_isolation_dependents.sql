-- +goose Up
-- Extends workspace isolation (20261221100000_workspaces.sql) to the tables
-- that hang off the covered ones, and to the audit log.
--
-- A dependent row takes its workspace from its parent at insert time, by a
-- trigger, so rows written by background jobs (which run without a workspace)
-- still land in their parent's workspace instead of the default one. The
-- audit log takes the workspace of the request that wrote the event, so tenant
-- administrators see only their own workspace's history while the hash chain
-- stays one chain (verification and export run for the whole platform).

-- +goose StatementBegin
CREATE FUNCTION kpivia_inherit_workspace() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    w uuid;
BEGIN
    -- TG_ARGV: parent table, parent key column, child column holding the parent key.
    EXECUTE format('SELECT workspace_id FROM %I WHERE %I = $1', TG_ARGV[0], TG_ARGV[1])
        INTO w USING (to_jsonb(NEW) ->> TG_ARGV[2])::uuid;
    IF w IS NOT NULL THEN
        NEW.workspace_id := w;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- When a parent moves to another workspace its dependents follow.
-- +goose StatementBegin
CREATE FUNCTION kpivia_cascade_workspace() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    -- TG_ARGV: child table, child column holding the parent key.
    IF NEW.workspace_id IS DISTINCT FROM OLD.workspace_id THEN
        EXECUTE format('UPDATE %I SET workspace_id = $1 WHERE %I = $2', TG_ARGV[0], TG_ARGV[1])
            USING NEW.workspace_id, NEW.id;
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    d record;
BEGIN
    FOR d IN SELECT * FROM (VALUES
        ('group_members',               'groups',               'group_id'),
        ('user_attributes',             'users',                'user_id'),
        ('semantic_model_versions',     'semantic_models',      'model_id'),
        ('content_versions',            'content_items',        'item_id'),
        ('dashboard_offline_settings',  'content_items',        'dashboard_id'),
        ('catalog_syncs',               'data_sources',         'data_source_id'),
        ('catalog_tables',              'data_sources',         'data_source_id'),
        ('upload_tables',               'data_sources',         'data_source_id'),
        ('extract_definitions',         'data_sources',         'data_source_id'),
        ('report_recipients',           'report_subscriptions', 'subscription_id'),
        ('report_runs',                 'report_subscriptions', 'subscription_id'),
        ('alert_recipients',            'alerts',               'alert_id'),
        ('alert_states',                'alerts',               'alert_id'),
        ('alert_events',                'alerts',               'alert_id'),
        ('input_rows',                  'input_tables',         'table_id'),
        ('input_row_history',           'input_tables',         'table_id'),
        ('metric_follows',              'users',                'owner_id'),
        ('refresh_jobs',                'users',                'owner_id'),
        ('api_tokens',                  'users',                'user_id')
    ) AS v(child, parent, fk) LOOP
        -- Constant default first: adding a column with a volatile default
        -- would rewrite the table.
        EXECUTE format('ALTER TABLE %I ADD COLUMN workspace_id uuid NOT NULL DEFAULT %L REFERENCES workspaces(id)',
            d.child, '00000000-0000-7000-8000-000000000001');
        EXECUTE format('ALTER TABLE %I ALTER COLUMN workspace_id SET DEFAULT kpivia_workspace()', d.child);
        -- Rows that already belong to a tenant's parent follow it.
        EXECUTE format('UPDATE %I c SET workspace_id = p.workspace_id FROM %I p WHERE p.id = c.%I AND p.workspace_id <> c.workspace_id',
            d.child, d.parent, d.fk);
        EXECUTE format('CREATE INDEX %I ON %I (workspace_id)', d.child || '_workspace_idx', d.child);
        EXECUTE format('CREATE TRIGGER inherit_workspace BEFORE INSERT ON %I FOR EACH ROW EXECUTE FUNCTION kpivia_inherit_workspace(%L, %L, %L)',
            d.child, d.parent, 'id', d.fk);
        EXECUTE format('CREATE TRIGGER cascade_workspace_%s AFTER UPDATE OF workspace_id ON %I FOR EACH ROW EXECUTE FUNCTION kpivia_cascade_workspace(%L, %L)',
            d.child, d.parent, d.child, d.fk);
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', d.child);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', d.child);
        EXECUTE format('CREATE POLICY workspace_isolation ON %I USING (kpivia_workspace_visible(workspace_id)) WITH CHECK (kpivia_workspace_visible(workspace_id))', d.child);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- Role assignments follow their principal, a user or a group.
-- +goose StatementBegin
CREATE FUNCTION kpivia_role_assignment_workspace() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    w uuid;
BEGIN
    IF NEW.principal_type = 'user' THEN
        SELECT workspace_id INTO w FROM users WHERE id = NEW.principal_id;
    ELSE
        SELECT workspace_id INTO w FROM groups WHERE id = NEW.principal_id;
    END IF;
    IF w IS NOT NULL THEN
        NEW.workspace_id := w;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

ALTER TABLE role_assignments ADD COLUMN workspace_id uuid NOT NULL DEFAULT '00000000-0000-7000-8000-000000000001' REFERENCES workspaces(id);
ALTER TABLE role_assignments ALTER COLUMN workspace_id SET DEFAULT kpivia_workspace();
UPDATE role_assignments r SET workspace_id = u.workspace_id FROM users u WHERE r.principal_type = 'user' AND u.id = r.principal_id AND u.workspace_id <> r.workspace_id;
UPDATE role_assignments r SET workspace_id = g.workspace_id FROM groups g WHERE r.principal_type = 'group' AND g.id = r.principal_id AND g.workspace_id <> r.workspace_id;
CREATE TRIGGER cascade_workspace_role_assignments AFTER UPDATE OF workspace_id ON users FOR EACH ROW EXECUTE FUNCTION kpivia_cascade_workspace('role_assignments', 'principal_id');
CREATE TRIGGER cascade_workspace_role_assignments AFTER UPDATE OF workspace_id ON groups FOR EACH ROW EXECUTE FUNCTION kpivia_cascade_workspace('role_assignments', 'principal_id');
CREATE INDEX role_assignments_workspace_idx ON role_assignments (workspace_id);
CREATE TRIGGER inherit_workspace BEFORE INSERT ON role_assignments FOR EACH ROW EXECUTE FUNCTION kpivia_role_assignment_workspace();
ALTER TABLE role_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON role_assignments USING (kpivia_workspace_visible(workspace_id)) WITH CHECK (kpivia_workspace_visible(workspace_id));

-- The audit log: the workspace of the request that wrote the event.
ALTER TABLE audit_events ADD COLUMN workspace_id uuid NOT NULL DEFAULT '00000000-0000-7000-8000-000000000001';  -- no foreign key: the log outlives a deleted workspace
ALTER TABLE audit_events ALTER COLUMN workspace_id SET DEFAULT kpivia_workspace();
CREATE INDEX audit_events_workspace_idx ON audit_events (workspace_id, seq);
ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON audit_events USING (kpivia_workspace_visible(workspace_id)) WITH CHECK (kpivia_workspace_visible(workspace_id));

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'group_members', 'user_attributes', 'semantic_model_versions', 'content_versions',
        'dashboard_offline_settings', 'catalog_syncs', 'catalog_tables', 'upload_tables',
        'extract_definitions', 'report_recipients', 'report_runs', 'alert_recipients',
        'alert_states', 'alert_events', 'input_rows', 'input_row_history', 'metric_follows',
        'refresh_jobs', 'api_tokens', 'role_assignments', 'audit_events'
    ] LOOP
        EXECUTE format('DROP POLICY workspace_isolation ON %I', t);
        EXECUTE format('ALTER TABLE %I NO FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP TRIGGER IF EXISTS inherit_workspace ON %I', t);
        EXECUTE format('ALTER TABLE %I DROP COLUMN workspace_id', t);
    END LOOP;
END
$$;
-- +goose StatementEnd
DROP FUNCTION kpivia_cascade_workspace() CASCADE;
DROP FUNCTION kpivia_role_assignment_workspace();
DROP FUNCTION kpivia_inherit_workspace();
