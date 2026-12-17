// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package database_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// workspacePool returns a pool that runs as a role without BYPASSRLS, like
// the production application role, with the workspace hooks installed.
func workspacePool(t *testing.T, db *pgtest.DB) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	role := fmt.Sprintf("kpivia_rls_%d_%s", os.Getpid(), db.Name)
	for _, q := range []string{
		fmt.Sprintf("CREATE ROLE %s NOSUPERUSER NOBYPASSRLS", role),
		fmt.Sprintf("GRANT ALL ON ALL TABLES IN SCHEMA public TO %s", role),
	} {
		if _, err := db.Pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), fmt.Sprintf("REVOKE ALL ON ALL TABLES IN SCHEMA public FROM %s", role))
		_, _ = db.Pool.Exec(context.Background(), "DROP ROLE IF EXISTS "+role)
	})
	pc, err := database.PoolConfig(db.Config())
	if err != nil {
		t.Fatal(err)
	}
	pc.MaxConns = 1 // forces connection reuse across contexts
	pc.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET ROLE "+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newWorkspace(t *testing.T, db *pgtest.DB, slug string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := db.Pool.Exec(t.Context(),
		`INSERT INTO workspaces (id, name, slug) VALUES ($1, $2, $2)`, id, slug); err != nil {
		t.Fatal(err)
	}
	return id
}

func countUsers(ctx context.Context, t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestIntegrationWorkspaceIsolation(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	pool := workspacePool(t, db)
	ctx := t.Context()
	a, b := newWorkspace(t, db, "acme"), newWorkspace(t, db, "globex")

	insert := func(ctx context.Context, email string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO users (id, email, display_name, status) VALUES ($1, $2, 'x', 'active')`,
			uuid.Must(uuid.NewV7()), email)
		return err
	}
	if err := insert(database.WithWorkspace(ctx, a), "a1@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := insert(database.WithWorkspace(ctx, a), "a2@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := insert(database.WithWorkspace(ctx, b), "b1@example.test"); err != nil {
		t.Fatal(err)
	}

	if n := countUsers(database.WithWorkspace(ctx, a), t, pool); n != 2 {
		t.Errorf("workspace A sees %d users, want 2", n)
	}
	if n := countUsers(database.WithWorkspace(ctx, b), t, pool); n != 1 {
		t.Errorf("workspace B sees %d users, want 1", n)
	}
	// No workspace in the context: the setting is reset, everything visible.
	if n := countUsers(ctx, t, pool); n != 3 {
		t.Errorf("unscoped sees %d users, want 3", n)
	}
	if n := countUsers(database.WithoutWorkspace(database.WithWorkspace(ctx, a)), t, pool); n != 3 {
		t.Errorf("WithoutWorkspace sees %d users, want 3", n)
	}

	// Cross-tenant update and delete touch nothing.
	tag, err := pool.Exec(database.WithWorkspace(ctx, b), "UPDATE users SET display_name = 'pwned' WHERE email = 'a1@example.test'")
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("cross-tenant update = %v, %v; want 0 rows", tag, err)
	}
	tag, err = pool.Exec(database.WithWorkspace(ctx, b), "DELETE FROM users WHERE email = 'a1@example.test'")
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("cross-tenant delete = %v, %v; want 0 rows", tag, err)
	}

	// WITH CHECK: a workspace cannot write rows into another one.
	_, err = pool.Exec(database.WithWorkspace(ctx, b),
		`INSERT INTO users (id, email, display_name, status, workspace_id) VALUES ($1, 'sneaky@example.test', 'x', 'active', $2)`,
		uuid.Must(uuid.NewV7()), a)
	if err == nil {
		t.Error("insert into another workspace succeeded, want a row-level security error")
	}
	_, err = pool.Exec(database.WithWorkspace(ctx, b), "UPDATE users SET workspace_id = $1 WHERE email = 'b1@example.test'", a)
	if err == nil {
		t.Error("moving a row into another workspace succeeded, want a row-level security error")
	}

	// Rows created without a workspace land in the default one.
	if err := insert(ctx, "d1@example.test"); err != nil {
		t.Fatal(err)
	}
	var ws uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT workspace_id FROM users WHERE email = 'd1@example.test'").Scan(&ws); err != nil {
		t.Fatal(err)
	}
	if want := uuid.MustParse("00000000-0000-7000-8000-000000000001"); ws != want {
		t.Errorf("default workspace = %s, want %s", ws, want)
	}
	// And rows created in a scoped context default to that workspace.
	if err := insert(database.WithWorkspace(ctx, b), "b2@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT workspace_id FROM users WHERE email = 'b2@example.test'").Scan(&ws); err != nil || ws != b {
		t.Errorf("scoped insert workspace = %s, %v; want %s", ws, err, b)
	}
}

func TestIntegrationWorkspaceCoversContentTables(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	rows, err := db.Pool.Query(t.Context(),
		`SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity
		   FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'workspace_id'
		  WHERE c.relkind = 'r'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var name string
		var rls, force bool
		if err := rows.Scan(&name, &rls, &force); err != nil {
			t.Fatal(err)
		}
		n++
		if !rls || !force {
			t.Errorf("%s: row security = %v, forced = %v; want both", name, rls, force)
		}
	}
	if n < 10 {
		t.Errorf("only %d tables carry workspace_id", n)
	}
}
