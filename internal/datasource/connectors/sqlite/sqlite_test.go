// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sqlite_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/sqlite"
)

var dialect = conformance.Dialect{
	Integer: "INTEGER", Float: "DOUBLE", Decimal: "DECIMAL(10,2)", String: "VARCHAR(200)",
	Boolean: "BOOLEAN", Date: "DATE", Timestamp: "TIMESTAMP", True: "1", False: "0",
}

func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range dialect.Statements() {
		if _, err := db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return dir
}

// Long-running and read-only: an unbounded recursive CTE.
const sleepQuery = `WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c) SELECT count(*) FROM c`

func TestConformance(t *testing.T) {
	dir := fixture(t)
	conformance.Run(t, conformance.Harness{
		Connector:   sqlite.New(),
		Config:      datasource.Config{Database: "fixture.db"},
		Options:     datasource.OpenOptions{DataDir: dir},
		Dialect:     dialect,
		Placeholder: func(int) string { return "?" },
		SleepQuery:  sleepQuery,
		// SQLite has no exact decimal type.
		Expect: map[string]datasource.Type{"d": datasource.TypeFloat},
	})
}

func TestPathConfinedToDataDir(t *testing.T) {
	dir := fixture(t)
	outside := filepath.Join(t.TempDir(), "outside.db")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.db")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "../fixture.db", outside, "link.db", "missing.db"} {
		_, err := datasource.Open(t.Context(), sqlite.New(), datasource.Config{Database: name},
			datasource.OpenOptions{DataDir: dir})
		if !errors.Is(err, datasource.ErrInvalidConfig) {
			t.Errorf("Database %q: err = %v, want ErrInvalidConfig", name, err)
		}
	}
	if _, err := datasource.Open(t.Context(), sqlite.New(), datasource.Config{Database: "fixture.db"},
		datasource.OpenOptions{}); !errors.Is(err, datasource.ErrInvalidConfig) {
		t.Errorf("no data dir: err = %v, want ErrInvalidConfig", err)
	}
}

func TestExpressionTypesInferred(t *testing.T) {
	dir := fixture(t)
	src, err := datasource.Open(t.Context(), sqlite.New(), datasource.Config{Database: "fixture.db"},
		datasource.OpenOptions{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	rs, err := src.Query(t.Context(), datasource.Query{SQL: "SELECT 1 AS a, 2.5 AS b, 'x' AS c, count(*) AS d FROM kp_numbers"})
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	want := []datasource.Type{datasource.TypeInteger, datasource.TypeFloat, datasource.TypeString, datasource.TypeInteger}
	for i, w := range want {
		if got := datasource.FieldType(rs.Schema().Field(i)); got != w {
			t.Errorf("column %d: %s, want %s", i, got, w)
		}
	}
	if !rs.Next() || rs.RecordBatch().NumRows() != 1 {
		t.Fatalf("want one row: %v", rs.Err())
	}
}
