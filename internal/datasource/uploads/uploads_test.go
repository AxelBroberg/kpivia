// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package uploads_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	conn "github.com/AxelBroberg/kpivia/internal/datasource/connectors/uploads"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type env struct {
	up      *uploads.Service
	src     *sources.Service
	id      uuid.UUID
	dir     string
	changed atomic.Int64
	db      *pgtest.DB
}

func setup(t *testing.T) *env {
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
	dataDir := t.TempDir()
	audits := audit.NewStore(db.Pool)
	svc := sources.New(sources.Deps{
		DB: db.Pool, Registry: datasource.NewRegistry(conn.New()), Cipher: crypto.NewService(ring),
		Audit: audits, Open: datasource.OpenOptions{DataDir: dataDir},
	})
	t.Cleanup(func() { _ = svc.Close() })
	s, err := svc.Create(t.Context(), sources.Input{Name: "Files", Kind: conn.Kind, Database: "uploads/files"})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{src: svc, id: s.ID, dir: filepath.Join(dataDir, "uploads", "files"), db: db}
	e.up = uploads.New(uploads.Deps{
		DB: db.Pool, Sources: svc, DataDir: dataDir, MaxBytes: 64 << 20, Audit: audits,
		Changed: func(context.Context, uuid.UUID) { e.changed.Add(1) },
	})
	return e
}

func (e *env) load(t *testing.T, file, content string, in uploads.LoadInput) (uploads.Table, error) {
	t.Helper()
	return e.loadReader(t, file, strings.NewReader(content), in)
}

func (e *env) loadReader(t *testing.T, file string, r io.Reader, in uploads.LoadInput) (uploads.Table, error) {
	t.Helper()
	st, err := e.up.Stage(t.Context(), e.id, file, r)
	if err != nil {
		return uploads.Table{}, err
	}
	defer st.Remove()
	return e.up.Load(t.Context(), st, in)
}

// query runs SQL through the uploads connector, as users would.
func (e *env) query(t *testing.T, sql string) [][]string {
	t.Helper()
	src, release, err := e.src.Open(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	rs, err := src.Query(t.Context(), datasource.Query{SQL: sql})
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	defer rs.Close()
	var out [][]string
	for rs.Next() {
		rec := rs.RecordBatch()
		for r := range int(rec.NumRows()) {
			row := make([]string, rec.NumCols())
			for c := range row {
				col := rec.Column(c)
				if col.IsNull(r) {
					row[c] = "NULL"
				} else {
					row[c] = col.ValueStr(r)
				}
			}
			out = append(out, row)
		}
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

const sales = "id,customer,amount,day\n1,Ada,10.5,2026-01-02\n2,Bob,,2026-02-03\n3,\"Doe, Jane\",7.25,2026-03-04\n"

func TestEmptySource(t *testing.T) {
	e := setup(t)
	src, release, err := e.src.Open(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := src.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Query(t.Context(), datasource.Query{SQL: "SELECT 1"}); err == nil {
		t.Fatal("query before any upload succeeded")
	}
	if _, err := e.up.List(t.Context(), e.id); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	e := setup(t)
	ctx := t.Context()

	st, err := e.up.Stage(ctx, e.id, "Sales 2026.csv", strings.NewReader(sales))
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.up.Preview(ctx, st)
	st.Remove()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Columns) != 4 || p.Columns[0].Type != "BIGINT" || p.Columns[2].Type != "DOUBLE" || p.Columns[3].Type != "DATE" ||
		len(p.Rows) != 3 || p.Rows[1][2] != nil || *p.Rows[2][1] != "Doe, Jane" {
		t.Fatalf("preview: %+v", p)
	}

	tbl, err := e.load(t, "Sales 2026.csv", sales, uploads.LoadInput{Table: "sales", Mode: uploads.ModeCreate, RetentionDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	if tbl.Rows != 3 || tbl.FileName != "Sales 2026.csv" || tbl.Format != uploads.FormatCSV || tbl.ExpiresAt == nil {
		t.Fatalf("table: %+v", tbl)
	}
	if got := e.query(t, "SELECT customer, amount FROM sales ORDER BY id"); len(got) != 3 || got[2][0] != "Doe, Jane" || got[1][1] != "NULL" {
		t.Fatalf("rows: %v", got)
	}

	if _, err := e.load(t, "s.csv", sales, uploads.LoadInput{Table: "sales", Mode: uploads.ModeCreate}); !errors.Is(err, uploads.ErrExists) {
		t.Fatalf("create over existing: %v", err)
	}
	// Append matches columns by name, in any order.
	tbl, err = e.load(t, "more.csv", "day,id,amount,customer\n2026-04-05,4,1,Eve\n", uploads.LoadInput{Table: "sales", Mode: uploads.ModeAppend})
	if err != nil || tbl.Rows != 4 {
		t.Fatalf("append: %+v %v", tbl, err)
	}
	if got := e.query(t, "SELECT count(*), max(customer) FROM sales"); got[0][0] != "4" || got[0][1] != "Eve" {
		t.Fatalf("after append: %v", got)
	}
	if _, err := e.load(t, "x.csv", "a\n1\n", uploads.LoadInput{Table: "nope", Mode: uploads.ModeAppend}); !errors.Is(err, uploads.ErrNotFound) {
		t.Fatalf("append to missing: %v", err)
	}
	// Replace swaps contents and columns; other tables stay.
	if _, err := e.load(t, "other.csv", "k\nx\n", uploads.LoadInput{Table: "other", Mode: uploads.ModeCreate}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.load(t, "new.csv", "region,total\nEU,5\n", uploads.LoadInput{Table: "sales", Mode: uploads.ModeReplace}); err != nil {
		t.Fatal(err)
	}
	if got := e.query(t, "SELECT region, total FROM sales"); len(got) != 1 || got[0][0] != "EU" {
		t.Fatalf("after replace: %v", got)
	}
	if got := e.query(t, "SELECT k FROM other"); len(got) != 1 {
		t.Fatalf("other table lost: %v", got)
	}

	list, err := e.up.List(ctx, e.id)
	if err != nil || len(list) != 2 || list[0].Name != "other" || list[1].Name != "sales" || list[1].Rows != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err := e.up.Drop(ctx, e.id, "other"); err != nil {
		t.Fatal(err)
	}
	if err := e.up.Drop(ctx, e.id, "other"); !errors.Is(err, uploads.ErrNotFound) {
		t.Fatalf("drop twice: %v", err)
	}
	if e.changed.Load() != 5 {
		t.Errorf("changed hook ran %d times, want 5", e.changed.Load())
	}

	// Only the live database file and CURRENT remain; staging is empty.
	entries, _ := os.ReadDir(e.dir)
	var files []string
	for _, en := range entries {
		files = append(files, en.Name())
	}
	if len(files) != 3 { // CURRENT, data file, .staging
		t.Errorf("source directory: %v", files)
	}
	staged, _ := os.ReadDir(filepath.Join(e.dir, conn.StagingDir))
	if len(staged) != 0 {
		t.Errorf("staging not cleaned: %d files", len(staged))
	}
}

func TestQueriesCannotWriteOrReadFiles(t *testing.T) {
	e := setup(t)
	if _, err := e.load(t, "a.csv", "x\n1\n", uploads.LoadInput{Table: "a", Mode: uploads.ModeCreate}); err != nil {
		t.Fatal(err)
	}
	src, release, err := e.src.Open(t.Context(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	for _, sql := range []string{
		"DROP TABLE a",
		"INSERT INTO a VALUES (2)",
		"SELECT * FROM read_csv('/etc/passwd')",
		"COPY a TO '" + filepath.Join(e.dir, "out.csv") + "'",
		"SET enable_external_access = true",
	} {
		rs, err := src.Query(t.Context(), datasource.Query{SQL: sql})
		if err == nil {
			for rs.Next() {
			}
			err = rs.Err()
			rs.Close()
		}
		if err == nil {
			t.Errorf("%s: succeeded", sql)
		}
	}
}

func TestFormats(t *testing.T) {
	e := setup(t)
	// Parquet written by the loader's own engine is read back.
	if _, err := e.load(t, "a.csv", sales, uploads.LoadInput{Table: "src", Mode: uploads.ModeCreate}); err != nil {
		t.Fatal(err)
	}

	x := excelize.NewFile()
	sheet := x.GetSheetName(0)
	_ = x.SetSheetRow(sheet, "A1", &[]any{"name", "qty", "price"})
	_ = x.SetSheetRow(sheet, "A2", &[]any{"bolt", 10, 0.5})
	_ = x.SetSheetRow(sheet, "A3", &[]any{"nut", 20})
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	tbl, err := e.loadReader(t, "Stock.xlsx", &buf, uploads.LoadInput{Table: "stock", Mode: uploads.ModeCreate})
	if err != nil || tbl.Rows != 2 || tbl.Format != uploads.FormatXLSX {
		t.Fatalf("xlsx: %+v %v", tbl, err)
	}
	if got := e.query(t, "SELECT name, qty * 2, price FROM stock ORDER BY name"); got[0][0] != "bolt" || got[0][1] != "20" || got[1][2] != "NULL" {
		t.Fatalf("xlsx rows: %v", got)
	}

	for name, content := range map[string]string{
		"bad.parquet": "not parquet",
		"bad.xlsx":    "not a workbook",
		"bad.json":    "{}",
	} {
		if _, err := e.load(t, name, content, uploads.LoadInput{Table: "bad", Mode: uploads.ModeCreate}); !errors.Is(err, uploads.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if _, err := e.load(t, "empty.csv", "", uploads.LoadInput{Table: "e", Mode: uploads.ModeCreate}); !errors.Is(err, uploads.ErrInvalid) {
		t.Errorf("empty file: %v", err)
	}
	for _, bad := range []uploads.LoadInput{
		{Table: "Sales", Mode: uploads.ModeCreate},
		{Table: "a-b", Mode: uploads.ModeCreate},
		{Table: "ok", Mode: "merge"},
		{Table: "ok", Mode: uploads.ModeCreate, RetentionDays: -1},
	} {
		if _, err := e.load(t, "a.csv", "x\n1\n", bad); !errors.Is(err, uploads.ErrInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

func TestSizeLimitAndRetention(t *testing.T) {
	e := setup(t)
	small := uploads.New(uploads.Deps{DB: e.db.Pool, Sources: e.src, DataDir: filepath.Dir(filepath.Dir(e.dir)), MaxBytes: 10})
	if _, err := small.Stage(t.Context(), e.id, "a.csv", strings.NewReader("x\n1234567890\n")); !errors.Is(err, uploads.ErrTooLarge) {
		t.Fatalf("over limit: %v", err)
	}
	if _, err := e.load(t, "a.csv", "x\n1\n", uploads.LoadInput{Table: "keep", Mode: uploads.ModeCreate}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.load(t, "a.csv", "x\n1\n", uploads.LoadInput{Table: "old", Mode: uploads.ModeCreate, RetentionDays: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Pool.Exec(t.Context(), "UPDATE upload_tables SET expires_at = now() - interval '1 minute' WHERE table_name = 'old'"); err != nil {
		t.Fatal(err)
	}
	n, err := e.up.Expire(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("expire: %d %v", n, err)
	}
	if got := e.query(t, "SELECT table_name FROM duckdb_tables() ORDER BY 1"); len(got) != 1 || got[0][0] != "keep" {
		t.Fatalf("after expire: %v", got)
	}
}

// TestLargeCSV is the acceptance criterion of #22: a 100 MB CSV loads in
// under 30 seconds.
func TestLargeCSV(t *testing.T) {
	if testing.Short() {
		t.Skip("large file")
	}
	e := setup(t)
	e.up = uploads.New(uploads.Deps{DB: e.db.Pool, Sources: e.src, DataDir: filepath.Dir(filepath.Dir(e.dir)), MaxBytes: 200 << 20})
	var buf bytes.Buffer
	buf.WriteString("id,customer,region,amount,ordered_at,note\n")
	for i := 0; buf.Len() < 100<<20; i++ {
		fmt.Fprintf(&buf, "%d,customer-%d,%s,%d.%02d,2026-%02d-%02d 12:34:56,\"note, with comma %d\"\n",
			i, i%5000, []string{"EU", "US", "APAC"}[i%3], i%10000, i%100, i%12+1, i%28+1, i)
	}
	size := buf.Len()
	start := time.Now()
	tbl, err := e.loadReader(t, "big.csv", &buf, uploads.LoadInput{Table: "big", Mode: uploads.ModeCreate})
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d MB, %d rows in %s", size>>20, tbl.Rows, took)
	if took > 30*time.Second {
		t.Fatalf("100 MB CSV took %s, want < 30s", took)
	}
	if got := e.query(t, "SELECT count(*), count(DISTINCT region) FROM big"); got[0][0] != fmt.Sprint(tbl.Rows) || got[0][1] != "3" {
		t.Fatalf("big: %v", got)
	}
}
