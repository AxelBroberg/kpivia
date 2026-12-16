// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package catalog_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/catalog"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/sqlite"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type env struct {
	cat    *catalog.Service
	src    *sources.Service
	jobs   *jobs.Client
	id     uuid.UUID
	sqlite string
}

func exec(t *testing.T, path string, stmts ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func setup(t *testing.T, work bool) env {
	t.Helper()
	db := pgtest.New(t)
	entry, err := crypto.GenerateKeyEntry("test")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "shop.db")
	exec(t, path,
		"CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT, email TEXT, personnummer TEXT, created_at TIMESTAMP)",
		"CREATE TABLE orders (id INTEGER PRIMARY KEY, customer_id INTEGER REFERENCES customers (id), amount DECIMAL(10,2))",
		"CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT)",
	)
	audits := audit.NewStore(db.Pool)
	svc := sources.New(sources.Deps{
		DB: db.Pool, Registry: datasource.NewRegistry(sqlite.New()), Cipher: crypto.NewService(ring),
		Audit: audits, Open: datasource.OpenOptions{DataDir: dir},
	})
	t.Cleanup(func() { _ = svc.Close() })
	s, err := svc.Create(t.Context(), sources.Input{Name: "Shop", Kind: sqlite.Kind, Database: "shop.db"})
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(catalog.Deps{DB: db.Pool, Sources: svc, Audit: audits})
	reg := jobs.NewRegistry()
	catalog.Register(reg, cat)
	jc, err := jobs.New(db.Pool, reg, slog.New(slog.DiscardHandler), jobs.Options{Work: work})
	if err != nil {
		t.Fatal(err)
	}
	cat.UseJobs(jc)
	return env{cat: cat, src: svc, jobs: jc, id: s.ID, sqlite: path}
}

func find(t *testing.T, c catalog.Catalog, table, column string) catalog.Column {
	t.Helper()
	for _, tb := range c.Tables {
		if tb.Name != table {
			continue
		}
		for _, col := range tb.Columns {
			if col.Name == column {
				return col
			}
		}
	}
	t.Fatalf("%s.%s not in catalogue", table, column)
	return catalog.Column{}
}

func TestSyncAndOverrides(t *testing.T) {
	e := setup(t, false)
	ctx := t.Context()
	if err := e.cat.Sync(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	c, err := e.cat.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Sync == nil || c.Sync.Status != catalog.StatusSucceeded || c.Sync.TableCount != 3 || len(c.Tables) != 3 {
		t.Fatalf("catalogue after sync: %+v (%d tables)", c.Sync, len(c.Tables))
	}
	for _, tc := range []struct {
		table, column string
		sem           catalog.SemanticType
		pii           bool
	}{
		{"customers", "email", catalog.SemanticEmail, true},
		{"customers", "name", catalog.SemanticPersonName, true},
		{"customers", "personnummer", catalog.SemanticNationalID, true},
		{"products", "name", catalog.SemanticNone, false},
		{"orders", "customer_id", catalog.SemanticIdentifier, false},
	} {
		col := find(t, c, tc.table, tc.column)
		if col.SemanticType != tc.sem || col.PII != tc.pii {
			t.Errorf("%s.%s: %q pii=%v, want %q pii=%v", tc.table, tc.column, col.SemanticType, col.PII, tc.sem, tc.pii)
		}
	}
	var orders catalog.Table
	for _, tb := range c.Tables {
		if tb.Name == "orders" {
			orders = tb
		}
	}
	if len(orders.ForeignKeys) != 1 || orders.ForeignKeys[0].ReferencedTable != "customers" || len(orders.PrimaryKey) != 1 {
		t.Fatalf("orders keys: pk %v fks %+v", orders.PrimaryKey, orders.ForeignKeys)
	}

	// Override: products.name is not personal; customers.name says so.
	pname := find(t, c, "products", "name")
	sem, yes := "product_name", true
	col, err := e.cat.SetOverride(ctx, pname.ID, catalog.Override{SemanticType: &sem, PII: &yes})
	if err != nil {
		t.Fatal(err)
	}
	if col.SemanticType != "product_name" || !col.PII || !col.Overridden || col.InferredPII {
		t.Fatalf("override: %+v", col)
	}
	bad := "Not Valid!"
	if _, err := e.cat.SetOverride(ctx, pname.ID, catalog.Override{SemanticType: &bad}); !errors.Is(err, catalog.ErrInvalid) {
		t.Fatalf("invalid semantic type: err = %v", err)
	}
	if _, err := e.cat.SetOverride(ctx, uuid.New(), catalog.Override{}); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("unknown column: err = %v", err)
	}

	// Change the source: a table and a column go away, a column appears.
	exec(t, e.sqlite,
		"DROP TABLE orders",
		"ALTER TABLE customers DROP COLUMN personnummer",
		"ALTER TABLE customers ADD COLUMN phone TEXT",
	)
	if err := e.cat.Sync(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	c, err = e.cat.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Tables) != 2 {
		t.Fatalf("tables after resync: %d, want 2", len(c.Tables))
	}
	if col := find(t, c, "customers", "phone"); col.SemanticType != catalog.SemanticPhone || !col.PII {
		t.Errorf("new column: %+v", col)
	}
	for _, tb := range c.Tables {
		for _, col := range tb.Columns {
			if col.Name == "personnummer" {
				t.Error("dropped column still catalogued")
			}
		}
	}
	if col := find(t, c, "products", "name"); col.ID != pname.ID || col.SemanticType != "product_name" || !col.Overridden {
		t.Errorf("override lost on resync: %+v", col)
	}
	// Clearing returns to the inferred values.
	col, err = e.cat.SetOverride(ctx, pname.ID, catalog.Override{})
	if err != nil {
		t.Fatal(err)
	}
	if col.Overridden || col.PII || col.SemanticType != catalog.SemanticNone {
		t.Fatalf("cleared override: %+v", col)
	}
}

func TestSyncFailureIsRecorded(t *testing.T) {
	e := setup(t, false)
	if err := os.WriteFile(e.sqlite, []byte("this is not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.cat.Sync(t.Context(), e.id); err == nil {
		t.Fatal("sync of a broken source succeeded")
	}
	c, err := e.cat.Get(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Sync == nil || c.Sync.Status != catalog.StatusFailed || c.Sync.Error == "" {
		t.Fatalf("sync status: %+v", c.Sync)
	}
}

func TestSyncSkipsDeletedSource(t *testing.T) {
	e := setup(t, false)
	ctx := t.Context()
	if err := e.src.Delete(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	// A deleted source is skipped, not failed.
	if err := e.cat.Sync(ctx, e.id); err != nil {
		t.Fatalf("sync of deleted source: %v", err)
	}
}

func TestSyncJob(t *testing.T) {
	e := setup(t, true)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- e.jobs.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("jobs: %v", err)
		}
	})
	st, err := e.cat.RequestSync(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != catalog.StatusQueued {
		t.Fatalf("status after request: %s", st.Status)
	}
	// A second request while one is pending is merged.
	if _, err := e.cat.RequestSync(t.Context(), e.id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		c, err := e.cat.Get(t.Context(), e.id)
		if err != nil {
			t.Fatal(err)
		}
		if c.Sync != nil && c.Sync.Status == catalog.StatusSucceeded && len(c.Tables) == 3 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("sync job did not finish: %+v", c.Sync)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
