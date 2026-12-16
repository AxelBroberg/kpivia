// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package database_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/database/queries"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func newMigrator(t *testing.T, url string) *database.Migrator {
	t.Helper()
	cc, err := database.MigrationConnConfig(dbConfig(url))
	if err != nil {
		t.Fatal(err)
	}
	m, err := database.NewMigrator(cc, discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func TestIntegrationMigrateUpStatusDown(t *testing.T) {
	t.Parallel()
	db := pgtest.NewEmpty(t)
	ctx := t.Context()
	m := newMigrator(t, db.URL)

	if p, err := m.Pending(ctx); err != nil || !p {
		t.Fatalf("Pending = %v, %v; want true", p, err)
	}
	res, err := m.Up(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) == 0 || res[0].Version != 1 || res[0].Name != "00001_bootstrap.sql" {
		t.Fatalf("Up = %+v", res)
	}
	if res, err := m.Up(ctx); err != nil || len(res) != 0 {
		t.Fatalf("second Up = %+v, %v", res, err)
	}
	st, err := m.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range st {
		if !s.Applied || s.AppliedAt.IsZero() {
			t.Errorf("after Up: %+v", s)
		}
	}

	var ext int
	if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM pg_extension WHERE extname = 'pg_trgm'").Scan(&ext); err != nil || ext != 1 {
		t.Errorf("pg_trgm installed = %d, %v", ext, err)
	}
	inst, err := queries.New(db.Pool).GetInstance(ctx)
	if err != nil || inst.InstanceID == uuid.Nil || inst.CreatedAt.IsZero() {
		t.Errorf("GetInstance = %+v, %v", inst, err)
	}

	// Roll everything back, then forward again: down migrations must work.
	for range st {
		if _, err := m.Down(ctx); err != nil {
			t.Fatalf("Down: %v", err)
		}
	}
	if cur, _, err := m.Versions(ctx); err != nil || cur != 0 {
		t.Fatalf("after Down: version %d, %v", cur, err)
	}
	if res, err := m.Down(ctx); err != nil || len(res) != 0 {
		t.Fatalf("Down at version 0 = %+v, %v", res, err)
	}
	if _, err := m.Up(ctx); err != nil {
		t.Fatalf("Up after Down: %v", err)
	}
}

func TestIntegrationConcurrentMigrations(t *testing.T) {
	t.Parallel()
	db := pgtest.NewEmpty(t)
	const n = 4
	var wg sync.WaitGroup
	applied := make([]int, n)
	errs := make([]error, n)
	for i := range n {
		m := newMigrator(t, db.URL)
		wg.Go(func() {
			res, err := m.Up(t.Context())
			applied[i], errs[i] = len(res), err
		})
	}
	wg.Wait()
	total := 0
	for i := range n {
		if errs[i] != nil {
			t.Errorf("migrator %d: %v", i, errs[i])
		}
		total += applied[i]
	}
	st, err := newMigrator(t, db.URL).Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if total != len(st) {
		t.Errorf("applied %d migrations in total across replicas, want %d (each exactly once)", total, len(st))
	}
}

func TestIntegrationConnectAndEnsureSchema(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	migrated := pgtest.New(t)
	pool, err := database.Connect(ctx, migrated.Config(), discard)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := database.EnsureSchema(ctx, migrated.Config(), pool, discard); err != nil {
		t.Errorf("EnsureSchema on migrated database: %v", err)
	}
	var timeout string
	if err := pool.QueryRow(ctx, "SHOW statement_timeout").Scan(&timeout); err != nil || timeout != "30s" {
		t.Errorf("statement_timeout = %q, %v", timeout, err)
	}

	empty := pgtest.NewEmpty(t)
	cfg := empty.Config()
	pool2, err := database.Connect(ctx, cfg, discard)
	if err != nil {
		t.Fatal(err)
	}
	defer pool2.Close()
	if err := database.EnsureSchema(ctx, cfg, pool2, discard); err == nil || !strings.Contains(err.Error(), "kpivia migrate up") {
		t.Errorf("EnsureSchema without auto-migrate on empty database: %v", err)
	}
	cfg.AutoMigrate = true
	if err := database.EnsureSchema(ctx, cfg, pool2, discard); err != nil {
		t.Fatalf("EnsureSchema with auto-migrate: %v", err)
	}
	if _, err := queries.New(pool2).GetInstance(ctx); err != nil {
		t.Errorf("GetInstance: %v", err)
	}
}

func TestIntegrationConnectWrongPasswordFailsImmediately(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	u, _ := url.Parse(db.URL)
	u.User = url.UserPassword(u.User.Username(), "wrong-s3cret")
	cfg := db.Config()
	cfg.URL = u.String()
	cfg.StartupTimeout = 0
	_, err := database.Connect(t.Context(), cfg, discard)
	if err == nil {
		t.Fatal("want error")
	}
	if strings.Contains(err.Error(), "wrong-s3cret") {
		t.Errorf("error leaks password: %v", err)
	}
	cfg.StartupTimeout = 1 << 62 // would retry forever if the error were treated as transient
	if _, err := database.Connect(t.Context(), cfg, discard); err == nil || !strings.Contains(err.Error(), "(1 attempts") {
		t.Errorf("authentication failure must not be retried: %v", err)
	}
}

// TestIntegrationLeastPrivilegeRoles checks the set-up described in
// docs/operations/database.md: a non-superuser migration role owns the schema
// and a separate application role can only read and write data.
func TestIntegrationLeastPrivilegeRoles(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := pgtest.NewEmpty(t)
	suffix := strings.TrimPrefix(db.Name, "test_")
	owner, app := "kpivia_owner_"+suffix, "kpivia_app_"+suffix
	exec(t, db.Pool,
		fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD 'owner-pw' NOSUPERUSER NOCREATEDB NOCREATEROLE", owner),
		fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD 'app-pw' NOSUPERUSER NOCREATEDB NOCREATEROLE", app),
		fmt.Sprintf("ALTER DATABASE %s OWNER TO %s", db.Name, owner),
		fmt.Sprintf("REVOKE ALL ON DATABASE %s FROM PUBLIC", db.Name),
		fmt.Sprintf("GRANT CONNECT ON DATABASE %s TO %s", db.Name, app),
		fmt.Sprintf("GRANT USAGE ON SCHEMA public TO %s", app),
		fmt.Sprintf("ALTER DEFAULT PRIVILEGES FOR ROLE %s IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %s", owner, app),
		fmt.Sprintf("ALTER DEFAULT PRIVILEGES FOR ROLE %s IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO %s", owner, app),
	)
	withUser := func(user, pw string) string {
		u, _ := url.Parse(db.URL)
		u.User = url.UserPassword(user, pw)
		return u.String()
	}

	cfg := db.Config()
	cfg.URL = withUser(app, "app-pw")
	cfg.MigrateURL = withUser(owner, "owner-pw")
	cfg.AutoMigrate = true
	pool, err := database.Connect(ctx, cfg, discard)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := database.EnsureSchema(ctx, cfg, pool, discard); err != nil {
		t.Fatalf("auto-migrate with migration role: %v", err)
	}
	cfg.AutoMigrate = false
	if err := database.EnsureSchema(ctx, cfg, pool, discard); err != nil {
		t.Fatalf("schema check with application role: %v", err)
	}
	if _, err := queries.New(pool).GetInstance(ctx); err != nil {
		t.Errorf("application role cannot read: %v", err)
	}
	if _, err := pool.Exec(ctx, "CREATE TABLE should_fail (id int)"); err == nil {
		t.Error("application role must not be able to create tables")
	}
	if _, err := pool.Exec(ctx, "DROP TABLE kpivia_instance"); err == nil {
		t.Error("application role must not be able to drop tables")
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := pool.Exec(context.Background(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}
