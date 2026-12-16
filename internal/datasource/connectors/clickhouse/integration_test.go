// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package clickhouse_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	ch "github.com/ClickHouse/clickhouse-go/v2"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/clickhouse"
	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
)

var server = conntest.ClickHouse

func TestMain(m *testing.M) {
	code := m.Run()
	server.Terminate()
	os.Exit(code)
}

const sleepQuery = "SELECT sleepEachRow(1) FROM numbers(30) SETTINGS max_block_size = 1 /* kpivia-conformance-sleep */"

type fixtureDB struct {
	opts    *ch.Options
	admin   *sql.DB
	name    string
	dialect conformance.Dialect
}

func (f fixtureDB) config() datasource.Config {
	host, port, _ := strings.Cut(f.opts.Addr[0], ":")
	p, _ := strconv.Atoi(port)
	return datasource.Config{
		Host: host, Port: p, Database: f.name,
		Username: f.opts.Auth.Username, Password: f.opts.Auth.Password,
		TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
	}
}

// newFixture creates a fresh database holding the conformance tables.
func newFixture(t *testing.T) fixtureDB {
	t.Helper()
	opts, err := ch.ParseDSN(server.Addr(t))
	if err != nil {
		t.Fatal(err)
	}
	// Columns without NOT NULL become Nullable, as in the other engines.
	opts.Settings = ch.Settings{"data_type_default_nullable": 1}
	admin := ch.OpenDB(opts)
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("kp_conf_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+name) })
	d := conformance.Dialect{
		Qualifier: name + ".",
		Integer:   "Int64", Float: "Float64", Decimal: "Decimal(10, 2)", String: "String",
		Boolean: "Bool", Date: "Date", Timestamp: "DateTime64(3, 'UTC')", True: "true", False: "false",
		TableSuffix: " ENGINE = MergeTree ORDER BY tuple()", NoConstraints: true,
	}
	for _, s := range d.Statements() {
		if _, err := admin.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%.80s: %v", s, err)
		}
	}
	return fixtureDB{opts: opts, admin: admin, name: name, dialect: d}
}

func TestConformance(t *testing.T) {
	f := newFixture(t)
	conformance.Run(t, conformance.Harness{
		Connector:   clickhouse.New(),
		Config:      f.config(),
		Dialect:     f.dialect,
		Placeholder: func(int) string { return "?" },
		SleepQuery:  sleepQuery,
		Schema:      f.name,
		SessionEscapes: []string{
			"SET readonly = 0",
			"SELECT 1 SETTINGS readonly = 0",
		},
		RunningQueries: func(ctx context.Context) (int, error) {
			var n uint64
			err := f.admin.QueryRowContext(ctx,
				`SELECT count() FROM system.processes
				 WHERE query LIKE '%kpivia-conformance-sleep%' AND query NOT LIKE '%system.processes%'`).Scan(&n)
			return int(n), err // #nosec G115 -- a handful of queries
		},
	})
}

// TestTypes covers ClickHouse types beyond the conformance fixture.
func TestTypes(t *testing.T) {
	f := newFixture(t)
	src, err := datasource.Open(t.Context(), clickhouse.New(), f.config(), datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	rs, err := src.Query(t.Context(), datasource.Query{SQL: `SELECT
		toUInt64(18446744073709551615) AS u64,
		toInt128('-170141183460469231731687303715884105728') AS i128,
		toUUID('01940000-0000-7000-8000-000000000001') AS id,
		toIPv4('10.0.0.1') AS ip,
		CAST('b', 'Enum8(''a'' = 1, ''b'' = 2)') AS e,
		toLowCardinality('x') AS lc,
		[1, 2, 3] AS arr,
		map('k', 1) AS m,
		toDate32('1900-01-01') AS d32,
		NULL AS nothing`})
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	if !rs.Next() {
		t.Fatalf("no rows: %v", rs.Err())
	}
	rec := rs.RecordBatch()
	want := map[string]struct {
		typ   datasource.Type
		value string
	}{
		"u64":  {datasource.TypeDecimal, "18446744073709551615"},
		"i128": {datasource.TypeDecimal, "-170141183460469231731687303715884105728"},
		"id":   {datasource.TypeString, "01940000-0000-7000-8000-000000000001"},
		"ip":   {datasource.TypeString, "10.0.0.1"},
		"e":    {datasource.TypeString, "b"},
		"lc":   {datasource.TypeString, "x"},
		"arr":  {datasource.TypeJSON, "[1,2,3]"},
		"m":    {datasource.TypeJSON, `{"k":1}`},
		"d32":  {datasource.TypeDate, "1900-01-01"},
	}
	for i, fld := range rec.Schema().Fields() {
		w, ok := want[fld.Name]
		if !ok {
			continue
		}
		if got := datasource.FieldType(fld); got != w.typ {
			t.Errorf("%s: type %s, want %s", fld.Name, got, w.typ)
			continue
		}
		if got := rec.Column(i).ValueStr(0); got != w.value {
			t.Errorf("%s: value %q, want %q", fld.Name, got, w.value)
		}
	}
}
