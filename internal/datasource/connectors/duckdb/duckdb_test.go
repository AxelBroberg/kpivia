// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package duckdb_test

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/duckdb/duckdb-go/v2"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/duckdb"
)

var dialect = conformance.Dialect{
	Qualifier: "kp.",
	Integer:   "BIGINT", Float: "DOUBLE", Decimal: "DECIMAL(10,2)", String: "VARCHAR",
	Boolean: "BOOLEAN", Date: "DATE", Timestamp: "TIMESTAMP_MS", True: "true", False: "false",
}

// fixture writes the conformance tables into a DuckDB file in a fresh
// data directory and returns the directory.
func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("duckdb", filepath.Join(dir, "shop.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := append([]string{"CREATE SCHEMA kp"}, dialect.Statements()...)
	for _, s := range stmts {
		if _, err := db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%.80s: %v", s, err)
		}
	}
	return dir
}

func harness(dir string) conformance.Harness {
	return conformance.Harness{
		Connector:   duckdb.New(),
		Config:      datasource.Config{Database: "shop.duckdb"},
		Options:     datasource.OpenOptions{DataDir: dir},
		Dialect:     dialect,
		Placeholder: func(n int) string { return "$" + string(rune('0'+n)) },
		// A cross join large enough to run for well over 30 seconds.
		SleepQuery: "SELECT count(*) FROM range(100000000000) a WHERE a.range % 7 = 3 /* kpivia-conformance-sleep */",
		Schema:     "kp",
		SessionEscapes: []string{
			"SET access_mode = 'READ_WRITE'",
			"SET enable_external_access = true",
			"SET lock_configuration = false",
		},
	}
}

func TestConformance(t *testing.T) {
	conformance.Run(t, harness(fixture(t)))
}

func open(t *testing.T, dir string, opts map[string]string) *datasource.Source {
	t.Helper()
	src, err := datasource.Open(t.Context(), duckdb.New(), datasource.Config{Database: "shop.duckdb", Options: opts},
		datasource.OpenOptions{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src
}

func query(t *testing.T, src *datasource.Source, q string) (map[string]string, map[string]datasource.Type, error) {
	t.Helper()
	rs, err := src.Query(t.Context(), datasource.Query{SQL: q})
	if err != nil {
		return nil, nil, err
	}
	defer rs.Close()
	vals, types := map[string]string{}, map[string]datasource.Type{}
	for rs.Next() {
		rec := rs.RecordBatch()
		for i, f := range rec.Schema().Fields() {
			types[f.Name] = datasource.FieldType(f)
			vals[f.Name] = rec.Column(i).ValueStr(0)
		}
	}
	return vals, types, rs.Err()
}

// TestNoExternalAccess checks that SQL cannot reach files, URLs or
// extensions outside the opened database, nor unlock the configuration.
func TestNoExternalAccess(t *testing.T) {
	dir := fixture(t)
	src := open(t, dir, nil)
	for _, q := range []string{
		"SELECT * FROM read_csv('/etc/passwd')",
		"SELECT * FROM read_text('/etc/hostname')",
		"SELECT * FROM 'http://169.254.169.254/latest/meta-data/'",
		"ATTACH '" + filepath.Join(dir, "other.duckdb") + "' AS other",
		"COPY kp.kp_customers TO '" + filepath.Join(dir, "out.csv") + "'",
		"INSTALL httpfs",
		"LOAD httpfs",
		"SET enable_external_access = true",
		"SET lock_configuration = false",
		"CREATE TABLE kp.evil AS SELECT 1",
	} {
		if _, _, err := query(t, src, q); err == nil {
			t.Errorf("%q succeeded", q)
		}
	}
}

func TestTypes(t *testing.T) {
	src := open(t, fixture(t), map[string]string{duckdb.OptionMemoryLimit: "256MB", duckdb.OptionThreads: "2"})
	vals, types, err := query(t, src, `SELECT
		18446744073709551615::UBIGINT AS u64,
		(-170141183460469231731687303715884105728)::HUGEINT AS huge,
		'01940000-0000-7000-8000-000000000001'::UUID AS id,
		INTERVAL 1 MONTH + INTERVAL 2 DAY + INTERVAL 1500 MILLISECOND AS iv,
		[1, 2, 3] AS arr,
		{'a': 1} AS st,
		MAP {1: 'x'} AS m,
		123.456::DECIMAL(6,3) AS dec,
		TIMESTAMPTZ '2024-02-29 12:34:56+01' AS tstz,
		TIME '12:34:56' AS tm`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		typ datasource.Type
		val string
	}{
		"u64":  {datasource.TypeDecimal, "18446744073709551615"},
		"huge": {datasource.TypeDecimal, "-170141183460469231731687303715884105728"},
		"id":   {datasource.TypeString, "01940000-0000-7000-8000-000000000001"},
		"iv":   {datasource.TypeString, "P1M2DT1.5S"},
		"arr":  {datasource.TypeJSON, "[1,2,3]"},
		"st":   {datasource.TypeJSON, `{"a":1}`},
		"m":    {datasource.TypeJSON, `{"1":"x"}`},
		"dec":  {datasource.TypeDecimal, "123.456"},
		"tstz": {datasource.TypeTimestamp, ""},
		"tm":   {datasource.TypeTime, ""},
	}
	for name, w := range want {
		if types[name] != w.typ {
			t.Errorf("%s: type %s, want %s", name, types[name], w.typ)
		}
		if w.val != "" && vals[name] != w.val {
			t.Errorf("%s: value %q, want %q", name, vals[name], w.val)
		}
	}
	if !strings.HasPrefix(vals["tstz"], "2024-02-29") {
		t.Errorf("tstz = %q", vals["tstz"])
	}
}

func TestInvalidOptions(t *testing.T) {
	dir := fixture(t)
	for _, opts := range []map[string]string{
		{duckdb.OptionMemoryLimit: "lots"},
		{duckdb.OptionMemoryLimit: "1GB', enable_external_access='true"},
		{duckdb.OptionThreads: "0"},
	} {
		_, err := datasource.Open(t.Context(), duckdb.New(), datasource.Config{Database: "shop.duckdb", Options: opts},
			datasource.OpenOptions{DataDir: dir})
		if err == nil {
			t.Errorf("%v accepted", opts)
		}
	}
	if _, err := datasource.Open(t.Context(), duckdb.New(), datasource.Config{Database: "../shop.duckdb"},
		datasource.OpenOptions{DataDir: dir}); err == nil {
		t.Error("path outside the data directory accepted")
	}
}
