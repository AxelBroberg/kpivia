-- Governed input tables (write-back foundation): table definitions, rows and
-- an immutable change history. Owned by internal/input.
-- See docs/adr/0021-input-tables.md.

-- +goose Up
CREATE TABLE input_tables (
    id             uuid        PRIMARY KEY,
    slug           text        NOT NULL UNIQUE CHECK (slug ~ '^[a-z][a-z0-9_]{0,62}$'),
    name           text        NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    description    text        NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    -- Typed column definitions with validation rules (internal/input.Column).
    columns        jsonb       NOT NULL,
    -- Who sees and who changes which rows: 'all' rows or only one's 'own'.
    -- People with manage on the table always see and change every row.
    read_scope     text        NOT NULL DEFAULT 'all' CHECK (read_scope IN ('all', 'own')),
    write_scope    text        NOT NULL DEFAULT 'own' CHECK (write_scope IN ('all', 'own')),
    -- History older than this many days is deleted; NULL keeps it until the
    -- table is deleted.
    retention_days integer     CHECK (retention_days IS NULL OR retention_days BETWEEN 1 AND 36500),
    version        integer     NOT NULL DEFAULT 1,
    created_by     uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE input_tables IS 'Kpivia-managed input tables (write-back); rows live in input_rows (internal/input).';

CREATE TABLE input_rows (
    id         uuid        PRIMARY KEY,
    table_id   uuid        NOT NULL REFERENCES input_tables (id) ON DELETE CASCADE,
    -- Validated against the table's columns, keyed by column name.
    data       jsonb       NOT NULL,
    -- The person who created the row; row ownership for read and write scope.
    owner_id   uuid        REFERENCES users (id) ON DELETE SET NULL,
    -- Optimistic concurrency: updates carry the version they were based on.
    version    integer     NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid        REFERENCES users (id) ON DELETE SET NULL
);
CREATE INDEX input_rows_table_idx ON input_rows (table_id, id);
CREATE INDEX input_rows_owner_idx ON input_rows (owner_id) WHERE owner_id IS NOT NULL;

COMMENT ON TABLE input_rows IS 'Current rows of input tables (internal/input).';

-- Every change of a row, with actor and before and after values. Append-only:
-- the trigger below allows only pseudonymisation (erasure) and, inside an
-- explicit purge, deletion for retention and table deletion.
CREATE TABLE input_row_history (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    table_id   uuid        NOT NULL REFERENCES input_tables (id) ON DELETE CASCADE,
    row_id     uuid        NOT NULL,
    version    integer     NOT NULL,
    op         text        NOT NULL CHECK (op IN ('insert', 'update', 'delete')),
    -- The actor is an opaque ID without a foreign key: it survives deletion of
    -- the user and is set to NULL when the person is erased.
    actor_id   uuid,
    changed    text[]      NOT NULL DEFAULT '{}',
    before     jsonb,
    after      jsonb,
    at         timestamptz NOT NULL DEFAULT now(),
    erased_at  timestamptz
);
CREATE INDEX input_row_history_row_idx ON input_row_history (table_id, row_id, seq);
CREATE INDEX input_row_history_at_idx ON input_row_history (table_id, at);
CREATE INDEX input_row_history_actor_idx ON input_row_history (actor_id) WHERE actor_id IS NOT NULL;

COMMENT ON TABLE input_row_history IS 'Immutable history of input table changes; erased by pseudonymisation (internal/input).';

-- +goose StatementBegin
CREATE FUNCTION input_row_history_guard() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF current_setting('kpivia.input_purge', true) = 'on' THEN
            RETURN OLD;
        END IF;
        RAISE EXCEPTION 'input_row_history is append-only' USING ERRCODE = 'restrict_violation';
    END IF;
    -- Pseudonymisation: only the values and the actor may change, and the
    -- entry is marked.
    IF NEW.seq IS DISTINCT FROM OLD.seq OR NEW.table_id IS DISTINCT FROM OLD.table_id
       OR NEW.row_id IS DISTINCT FROM OLD.row_id OR NEW.version IS DISTINCT FROM OLD.version
       OR NEW.op IS DISTINCT FROM OLD.op OR NEW.changed IS DISTINCT FROM OLD.changed
       OR NEW.at IS DISTINCT FROM OLD.at
       OR current_setting('kpivia.input_erase', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'input_row_history is append-only' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER input_row_history_guard BEFORE UPDATE OR DELETE ON input_row_history
    FOR EACH ROW EXECUTE FUNCTION input_row_history_guard();

-- +goose Down
DROP TRIGGER input_row_history_guard ON input_row_history;
DROP FUNCTION input_row_history_guard();
DROP TABLE input_row_history;
DROP TABLE input_rows;
DROP TABLE input_tables;
