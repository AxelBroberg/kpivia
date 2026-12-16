// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package store_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// testDBs maps managers to the databases they were created on.
var testDBs sync.Map

func newManager(t *testing.T, mod func(*store.Config)) (*store.Manager, string, *pgtest.DB) {
	t.Helper()
	db := pgtest.New(t)
	kr, err := crypto.ParseKeyring("k1:" + strings.Repeat("A", 43) + "=")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "extracts")
	cfg := store.Config{
		Dir: dir, QuotaBytes: 1 << 30, MaxExtractBytes: 1 << 30, MemoryLimitMB: 256, Threads: 2,
		Grace: time.Minute, Encryption: store.EncryptionMbedTLS,
	}
	if mod != nil {
		mod(&cfg)
	}
	m, err := store.New(cfg, db.Pool, crypto.NewService(kr), audit.Nop{})
	if err != nil {
		t.Fatal(err)
	}
	testDBs.Store(m, db)
	t.Cleanup(func() { _ = m.Close(); testDBs.Delete(m) })
	return m, dir, db
}

// newExtract inserts a data source and a minimal extract definition, the rows
// generations belong to.
func newExtract(t *testing.T, m *store.Manager) uuid.UUID {
	t.Helper()
	v, _ := testDBs.Load(m)
	db := v.(*pgtest.DB)
	ds, ex := uuid.New(), uuid.New()
	if _, err := db.Pool.Exec(t.Context(), "INSERT INTO data_sources (id, name, kind) VALUES ($1, $2, 'postgres')", ds, "ds-"+ds.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(t.Context(), `INSERT INTO extract_definitions (id, name, data_source_id, source_kind, source_table, cron, timezone, max_staleness_seconds)
		VALUES ($1, 'e', $2, 'table', 't', '0 * * * *', 'UTC', 3600)`, ex, ds); err != nil {
		t.Fatal(err)
	}
	return ex
}

func build(t *testing.T, m *store.Manager, id uuid.UUID, val int) store.Generation {
	t.Helper()
	ctx := t.Context()
	st, err := m.Begin(ctx, id, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, "CREATE TABLE extract.t AS SELECT ?::INTEGER AS v, 'secret-marker-value' AS s", val); err != nil {
		t.Fatal(err)
	}
	g, err := st.Promote(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func read(t *testing.T, r *store.Reader) int {
	t.Helper()
	var v int
	if err := r.DB.QueryRowContext(t.Context(), "SELECT v FROM extract.t").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPromoteSwapsServingGeneration(t *testing.T) {
	m, dir, _ := newManager(t, nil)
	ctx := t.Context()
	id := newExtract(t, m)
	if _, err := m.OpenPromoted(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("before promote: %v", err)
	}
	g1 := build(t, m, id, 1)
	r1, err := m.OpenPromoted(ctx, id)
	if err != nil || read(t, r1) != 1 {
		t.Fatalf("g1: %v", err)
	}
	defer r1.Close()

	g2 := build(t, m, id, 2)
	r2, err := m.OpenPromoted(ctx, id)
	if err != nil || read(t, r2) != 2 || r2.Gen.ID != g2.ID {
		t.Fatalf("g2: %v", err)
	}
	defer r2.Close()
	// A reader that started on g1 still works during the grace period.
	if read(t, r1) != 1 {
		t.Fatal("old reader broke")
	}
	if again, err := m.Open(ctx, g1.ID); err != nil || read(t, again) != 1 {
		t.Fatalf("open retired in grace: %v", err)
	} else {
		again.Close()
	}
	if fi, err := os.Stat(filepath.Join(dir, g2.ID.String()+".duckdb")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file mode: %v %v", fi, err)
	}
}

func TestStagingIsNeverReadable(t *testing.T) {
	m, _, _ := newManager(t, nil)
	st, err := m.Begin(t.Context(), newExtract(t, m), 100)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Abort(t.Context()) }()
	if _, err := m.Open(t.Context(), st.Gen.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("staging readable: %v", err)
	}
}

func TestFilesAreEncrypted(t *testing.T) {
	m, dir, _ := newManager(t, nil)
	g := build(t, m, newExtract(t, m), 7)
	b, err := os.ReadFile(filepath.Join(dir, g.ID.String()+".duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("secret-marker-value")) {
		t.Fatal("plaintext found in generation file")
	}
}

func TestVolumeModeStoresPlainFiles(t *testing.T) {
	m, dir, _ := newManager(t, func(c *store.Config) { c.Encryption = store.EncryptionVolume })
	g := build(t, m, newExtract(t, m), 7)
	if g.Encryption != "volume" {
		t.Fatalf("mode: %s", g.Encryption)
	}
	r, err := m.Open(t.Context(), g.ID)
	if err != nil || read(t, r) != 7 {
		t.Fatalf("read: %v", err)
	}
	r.Close()
	_ = dir
}

func TestSweepDestroysKeyAndFileAfterGrace(t *testing.T) {
	m, dir, db := newManager(t, nil)
	ctx := t.Context()
	id := newExtract(t, m)
	g1 := build(t, m, id, 1)
	g2 := build(t, m, id, 2)

	if n, err := m.Sweep(ctx); err != nil || n != 0 {
		t.Fatalf("sweep inside grace: %d %v", n, err)
	}
	m.SetClock(func() time.Time { return time.Now().Add(2 * time.Minute) })
	if n, err := m.Sweep(ctx); err != nil || n != 1 {
		t.Fatalf("sweep after grace: %d %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, g1.ID.String()+".duckdb")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retired file remains: %v", err)
	}
	if _, err := m.Open(ctx, g1.ID); !errors.Is(err, store.ErrGone) {
		t.Fatalf("destroyed generation opens: %v", err)
	}
	var keyLen int
	if err := db.Pool.QueryRow(ctx, "SELECT coalesce(length(wrapped_key), 0) FROM extract_generations WHERE id = $1", g1.ID).Scan(&keyLen); err != nil || keyLen != 0 {
		t.Fatalf("key not destroyed: %d %v", keyLen, err)
	}
	r, err := m.Open(ctx, g2.ID)
	if err != nil || read(t, r) != 2 {
		t.Fatalf("serving generation lost: %v", err)
	}
	r.Close()
}

func TestPurgeDestroysEverythingNow(t *testing.T) {
	m, dir, _ := newManager(t, nil)
	id := newExtract(t, m)
	build(t, m, id, 1)
	g2 := build(t, m, id, 2)
	if err := m.Purge(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := m.OpenPromoted(t.Context(), id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("serving after purge: %v", err)
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".duckdb") || strings.HasSuffix(e.Name(), ".wal") {
			t.Fatalf("file left after purge: %s (%s)", e.Name(), g2.ID)
		}
	}
}

func TestQuotaAndDiskGuardsRefuseBeforeStart(t *testing.T) {
	m, dir, _ := newManager(t, func(c *store.Config) { c.QuotaBytes = 1000; c.MaxExtractBytes = 600 })
	ctx := t.Context()
	id := newExtract(t, m)
	if _, err := m.Begin(ctx, id, 700); !errors.Is(err, store.ErrQuota) {
		t.Fatalf("per-extract: %v", err)
	}
	st, err := m.Begin(ctx, id, 500)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Begin(ctx, newExtract(t, m), 600); !errors.Is(err, store.ErrQuota) {
		t.Fatalf("global (reservation counted): %v", err)
	}
	if err := st.Abort(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Begin(ctx, newExtract(t, m), 600); err != nil {
		t.Fatalf("after abort the reservation is free: %v", err)
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".duckdb") && e.Name() == st.Gen.ID.String()+".duckdb" {
			t.Fatal("aborted file remains")
		}
	}
	// A refused Begin leaves no file behind.
	n := 0
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".duckdb") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("want one live file, have %d", n)
	}

	huge, _, _ := newManager(t, func(c *store.Config) { c.MinFreeBytes = 1 << 62 })
	if _, err := huge.Begin(ctx, newExtract(t, huge), 1); !errors.Is(err, store.ErrDiskFull) {
		t.Fatalf("disk guard: %v", err)
	}
}

func TestSweepRemovesStaleStagingAndOrphans(t *testing.T) {
	m, dir, _ := newManager(t, func(c *store.Config) { c.StagingTimeout = time.Hour })
	ctx := context.Background()
	st, err := m.Begin(ctx, newExtract(t, m), 10)
	if err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(dir, uuid.NewString()+".duckdb")
	if err := os.WriteFile(orphan, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.SetClock(func() time.Time { return time.Now().Add(2 * time.Hour) })
	_ = os.Chtimes(orphan, time.Now().Add(-3*time.Hour), time.Now().Add(-3*time.Hour))
	if _, err := m.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{orphan, filepath.Join(dir, st.Gen.ID.String()+".duckdb")} {
		if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s remains: %v", f, err)
		}
	}
}
