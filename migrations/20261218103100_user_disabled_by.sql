-- Who disabled a person: an administrator in Kpivia, or the identity provider
-- through SCIM. SCIM may re-enable only what it disabled itself.

-- +goose Up
ALTER TABLE users ADD COLUMN disabled_by text CHECK (disabled_by IN ('admin', 'scim'));

-- Existing disabled people: SCIM if the latest disable event says so, else an
-- administrator (the safe side: SCIM does not re-enable them).
UPDATE users u SET disabled_by = CASE WHEN EXISTS (
        SELECT 1 FROM (
            SELECT details FROM audit_events
            WHERE action = 'user.disable' AND target_type = 'user' AND target_id = u.id::text
            ORDER BY seq DESC LIMIT 1
        ) last WHERE (last.details::jsonb ->> 'via') = 'scim'
    ) THEN 'scim' ELSE 'admin' END
WHERE u.status = 'disabled';

ALTER TABLE users ADD CONSTRAINT users_disabled_by_status CHECK (disabled_by IS NULL OR status = 'disabled');

COMMENT ON COLUMN users.disabled_by IS 'admin: disabled in Kpivia, SCIM cannot re-enable; scim: disabled by the identity provider. NULL unless status is disabled.';

-- +goose Down
ALTER TABLE users DROP CONSTRAINT users_disabled_by_status;
ALTER TABLE users DROP COLUMN disabled_by;
