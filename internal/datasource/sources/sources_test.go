// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sources_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/postgres"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/sqlite"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type recorder struct {
	mu     sync.Mutex
	events []audit.Event
}

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
	return e.Validate()
}

func (r *recorder) actions() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, e := range r.events {
		out = append(out, e.Action+":"+string(e.Outcome))
	}
	return out
}

func newService(t *testing.T) (*sources.Service, *recorder, string) {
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
	sdb, err := sql.Open("sqlite", filepath.Join(dir, "shop.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sdb.ExecContext(t.Context(), "CREATE TABLE t (x INTEGER); INSERT INTO t VALUES (1), (2)"); err != nil {
		t.Fatal(err)
	}
	_ = sdb.Close()
	rec := &recorder{}
	svc := sources.New(sources.Deps{
		DB:       db.Pool,
		Registry: datasource.NewRegistry(sqlite.New(), postgres.New()),
		Cipher:   crypto.NewService(ring),
		Audit:    rec,
		Actor: func(context.Context) audit.Actor {
			return audit.Actor{Type: audit.ActorUser, ID: "user-1", Name: "Ada"}
		},
		Open: datasource.OpenOptions{DataDir: dir},
	})
	t.Cleanup(func() { _ = svc.Close() })
	return svc, rec, db.URL
}

func ptr(s string) *string { return &s }

func TestLifecycle(t *testing.T) {
	svc, rec, _ := newService(t)
	ctx := t.Context()

	src, err := svc.Create(ctx, sources.Input{Name: " Shop ", Kind: sqlite.Kind, Database: "shop.db"})
	if err != nil {
		t.Fatal(err)
	}
	if src.Name != "Shop" || src.Version != 1 || src.CreatedBy != "user-1" || src.TLS.Mode != datasource.TLSVerifyFull {
		t.Fatalf("created %+v", src)
	}
	if _, err := svc.Create(ctx, sources.Input{Name: "shop", Kind: sqlite.Kind, Database: "shop.db"}); !errors.Is(err, sources.ErrConflict) {
		t.Fatalf("duplicate name (case-insensitive): %v", err)
	}

	s, release, err := svc.Open(ctx, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := s.Query(ctx, datasource.Query{SQL: "SELECT count(*) AS n FROM t"})
	if err != nil {
		t.Fatal(err)
	}
	if !rs.Next() || rs.RecordBatch().NumRows() != 1 {
		t.Fatalf("query: %v", rs.Err())
	}
	_ = rs.Close()
	s2, release2, err := svc.Open(ctx, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s2 != s {
		t.Fatal("second Open did not reuse the pool")
	}
	release2()

	if _, err := svc.Update(ctx, src.ID, 99, sources.Input{Name: "Shop"}); !errors.Is(err, sources.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	upd, err := svc.Update(ctx, src.ID, 1, sources.Input{Name: "Shop data", Database: "shop.db", Description: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Version != 2 || upd.Kind != sqlite.Kind || upd.Name != "Shop data" {
		t.Fatalf("updated %+v", upd)
	}
	// The old pool is still usable by its holder until released.
	if err := s.Ping(ctx); err != nil {
		t.Fatalf("retired pool closed while in use: %v", err)
	}
	release()
	s3, release3, err := svc.Open(ctx, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s3 == s {
		t.Fatal("Open after update returned the old pool")
	}
	release3()

	res, err := svc.TestStored(ctx, src.ID)
	if err != nil || !res.OK {
		t.Fatalf("TestStored = %+v, %v", res, err)
	}
	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %v, %v", list, err)
	}
	if err := svc.Delete(ctx, src.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, src.ID); !errors.Is(err, sources.ErrNotFound) {
		t.Fatalf("Get after delete: %v", err)
	}
	if err := svc.Delete(ctx, src.ID); !errors.Is(err, sources.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	want := "datasource.create:success datasource.update:success datasource.test:success datasource.delete:success"
	if got := strings.Join(rec.actions(), " "); got != want {
		t.Fatalf("audit = %s\nwant %s", got, want)
	}
}

func TestSecretsEncryptedAndWriteOnly(t *testing.T) {
	svc, rec, dbURL := newService(t)
	ctx := t.Context()
	src, err := svc.Create(ctx, sources.Input{
		Name: "Warehouse", Kind: postgres.Kind, Host: "db.internal", Database: "dw", Username: "kpivia",
		Password: ptr("s3cret-password"),
		Options:  map[string]string{postgres.OptionApplicationName: "bi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !src.HasPassword || src.Options[postgres.OptionApplicationName] != "bi" {
		t.Fatalf("created %+v", src)
	}
	// The password is not stored in plaintext anywhere in the row.
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var dump string
	if err := db.QueryRowContext(ctx, "SELECT d::text FROM data_sources d WHERE id = $1", src.ID).Scan(&dump); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(dump, "s3cret-password") {
		t.Fatal("password stored in plaintext")
	}
	// Updating without a password keeps it; an empty string clears it.
	upd, err := svc.Update(ctx, src.ID, src.Version, sources.Input{Name: "Warehouse", Host: "db2.internal", Database: "dw", Username: "kpivia"})
	if err != nil || !upd.HasPassword {
		t.Fatalf("update without password: %+v %v", upd, err)
	}
	upd, err = svc.Update(ctx, src.ID, upd.Version, sources.Input{Name: "Warehouse", Host: "db2.internal", Database: "dw", Username: "kpivia", Password: ptr("")})
	if err != nil || upd.HasPassword {
		t.Fatalf("clear password: %+v %v", upd, err)
	}
	// Audit details never carry secrets.
	for _, e := range rec.events {
		for _, v := range e.Details {
			if strings.Contains(strings.ToLower(toString(v)), "s3cret") {
				t.Fatalf("secret in audit details: %+v", e)
			}
		}
	}
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if ss, ok := v.([]string); ok {
		return strings.Join(ss, ",")
	}
	return ""
}

func TestValidation(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := t.Context()
	bad := []sources.Input{
		{Name: "", Kind: sqlite.Kind, Database: "shop.db"},
		{Name: "x", Kind: "nope"},
		{Name: "x", Kind: postgres.Kind}, // no host
		{Name: "x", Kind: postgres.Kind, Host: "h", Options: map[string]string{"evil": "1"}},
		{Name: "x", Kind: postgres.Kind, Host: "h", TLS: sources.TLSInput{Mode: "maybe"}},
		{Name: "x", Kind: postgres.Kind, Host: "h", Limits: datasource.Limits{MaxRows: 1 << 40}},
		{Name: strings.Repeat("x", 201), Kind: sqlite.Kind, Database: "shop.db"},
	}
	for i, in := range bad {
		if _, err := svc.Create(ctx, in); !errors.Is(err, sources.ErrInvalid) {
			t.Errorf("case %d: err = %v, want ErrInvalid", i, err)
		}
	}
}

func TestTestConnection(t *testing.T) {
	svc, rec, _ := newService(t)
	ctx := t.Context()
	res, err := svc.Test(ctx, nil, sources.Input{Kind: sqlite.Kind, Database: "shop.db"})
	if err != nil || !res.OK {
		t.Fatalf("sqlite test = %+v, %v", res, err)
	}
	res, err = svc.Test(ctx, nil, sources.Input{
		Kind: postgres.Kind, Host: "169.254.169.254", Username: "u", Password: ptr("hunter2-secret"),
		TLS: sources.TLSInput{Mode: datasource.TLSDisable},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !strings.Contains(res.Error, "egress") || strings.Contains(res.Error, "hunter2") {
		t.Fatalf("metadata address test = %+v", res)
	}
	if got := strings.Join(rec.actions(), " "); got != "datasource.test:success datasource.test:failure" {
		t.Fatalf("audit = %s", got)
	}
}
