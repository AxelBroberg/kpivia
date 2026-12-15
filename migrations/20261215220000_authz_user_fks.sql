-- Ties RBAC principals to the users table of the identity module (issue
-- #14). group_members gets a real foreign key; role_assignments and
-- resource_grants hold user or group principals in one column, so triggers
-- check that a user principal exists and remove its rows when the user is
-- deleted. Users are normally disabled rather than deleted; deleting one
-- should still go through authz.Service.RemoveUser, which keeps an
-- administrator.

-- +goose Up
DELETE FROM group_members m WHERE NOT EXISTS (SELECT 1 FROM users u WHERE u.id = m.user_id);
ALTER TABLE group_members
    ADD CONSTRAINT group_members_user_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;

-- +goose StatementBegin
CREATE FUNCTION authz_check_principal() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF NEW.principal_type = 'user' THEN
        PERFORM 1 FROM users WHERE id = NEW.principal_id FOR KEY SHARE;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'user % does not exist', NEW.principal_id
                USING ERRCODE = 'foreign_key_violation';
        END IF;
    ELSE
        PERFORM 1 FROM groups WHERE id = NEW.principal_id FOR KEY SHARE;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'group % does not exist', NEW.principal_id
                USING ERRCODE = 'foreign_key_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION authz_remove_principal() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
BEGIN
    DELETE FROM role_assignments WHERE principal_type = TG_ARGV[0] AND principal_id = OLD.id;
    DELETE FROM resource_grants WHERE principal_type = TG_ARGV[0] AND principal_id = OLD.id;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd

DELETE FROM role_assignments a WHERE a.principal_type = 'user'
    AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = a.principal_id);
DELETE FROM resource_grants g WHERE g.principal_type = 'user'
    AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = g.principal_id);

CREATE TRIGGER role_assignments_principal BEFORE INSERT OR UPDATE ON role_assignments
    FOR EACH ROW EXECUTE FUNCTION authz_check_principal();
CREATE TRIGGER resource_grants_principal BEFORE INSERT OR UPDATE ON resource_grants
    FOR EACH ROW EXECUTE FUNCTION authz_check_principal();
CREATE TRIGGER users_remove_principal AFTER DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION authz_remove_principal('user');
CREATE TRIGGER groups_remove_principal AFTER DELETE ON groups
    FOR EACH ROW EXECUTE FUNCTION authz_remove_principal('group');

-- +goose Down
DROP TRIGGER groups_remove_principal ON groups;
DROP TRIGGER users_remove_principal ON users;
DROP TRIGGER resource_grants_principal ON resource_grants;
DROP TRIGGER role_assignments_principal ON role_assignments;
DROP FUNCTION authz_remove_principal();
DROP FUNCTION authz_check_principal();
ALTER TABLE group_members DROP CONSTRAINT group_members_user_fk;
