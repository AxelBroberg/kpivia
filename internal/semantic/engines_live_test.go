// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	_ "github.com/ClickHouse/clickhouse-go/v2" // database/sql driver "clickhouse"
	gomysql "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb" // database/sql driver "sqlserver"
	_ "modernc.org/sqlite"              // database/sql driver "sqlite"

	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) {
	pgtest.Main(m, conntest.MySQL.Terminate, conntest.MSSQL.Terminate, conntest.ClickHouse.Terminate)
}

// engine is a database other than PostgreSQL (which compile_live_test.go
// covers through pgtest) that the compiled SQL runs on.
type engine struct {
	dialect string
	// open returns a connection configured as the connector configures it
	// (see internal/datasource/connectors), with an empty shop schema.
	open func(t *testing.T) *sql.DB
}

var engines = []engine{
	{"mysql", func(t *testing.T) *sql.DB {
		cfg, err := gomysql.ParseDSN(conntest.MySQL.Addr(t))
		if err != nil {
			t.Fatal(err)
		}
		cfg.ParseTime = true
		cfg.Params = map[string]string{"time_zone": "'+00:00'"} // as the connector sets it
		db := openDB(t, "mysql", cfg.FormatDSN())
		exec(t, db, "DROP DATABASE IF EXISTS shop", "CREATE DATABASE shop")
		return db
	}},
	{"mssql", func(t *testing.T) *sql.DB {
		db := openDB(t, "sqlserver", conntest.MSSQL.Addr(t)+"?database=master")
		exec(t, db,
			"IF OBJECT_ID('shop.order_items') IS NOT NULL DROP TABLE shop.order_items",
			"IF OBJECT_ID('shop.orders') IS NOT NULL DROP TABLE shop.orders",
			"IF OBJECT_ID('shop.customers') IS NOT NULL DROP TABLE shop.customers",
			"IF SCHEMA_ID('shop') IS NOT NULL DROP SCHEMA shop",
			"CREATE SCHEMA shop")
		return db
	}},
	{"clickhouse", func(t *testing.T) *sql.DB {
		u, err := url.Parse(conntest.ClickHouse.Addr(t))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		// The connector's session settings.
		q.Set("join_use_nulls", "1")
		q.Set("cast_string_to_date_time_mode", "best_effort")
		u.RawQuery = q.Encode()
		db := openDB(t, "clickhouse", u.String())
		exec(t, db, "DROP DATABASE IF EXISTS shop", "CREATE DATABASE shop")
		return db
	}},
	{"sqlite", func(t *testing.T) *sql.DB {
		conntest.RequireIntegration(t)
		db := openDB(t, "sqlite", ":memory:")
		exec(t, db, "ATTACH ':memory:' AS shop")
		return db
	}},
}

func openDB(t *testing.T, driver, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1) // SQLite's attached in-memory schema is per connection
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// shopTables returns the DDL for the shop fixture on each engine.
func shopTables(name string) []string {
	ts, num, txt := "timestamptz", "numeric", "text"
	switch name {
	case "mysql":
		ts, num, txt = "timestamp", "decimal(12,2)", "varchar(100)"
	case "mssql":
		ts, num, txt = "datetimeoffset", "decimal(12,2)", "nvarchar(100)"
	case "sqlite":
		ts = "text"
	case "clickhouse":
		return []string{
			"CREATE TABLE shop.customers (id Int32, name Nullable(String), email Nullable(String), country Nullable(String), created_on Nullable(Date)) ENGINE = Memory",
			"CREATE TABLE shop.orders (id Int32, customer_id Nullable(Int32), status Nullable(String), amount Nullable(Decimal(12,2)), ordered_at Nullable(DateTime('UTC'))) ENGINE = Memory",
			"CREATE TABLE shop.order_items (id Int32, order_id Nullable(Int32), product Nullable(String), quantity Nullable(Int32)) ENGINE = Memory",
		}
	}
	return []string{
		"CREATE TABLE shop.customers (id int PRIMARY KEY, name " + txt + ", email " + txt + ", country " + txt + ", created_on date)",
		"CREATE TABLE shop.orders (id int PRIMARY KEY, customer_id int, status " + txt + ", amount " + num + ", ordered_at " + ts + ")",
		"CREATE TABLE shop.order_items (id int PRIMARY KEY, order_id int, product " + txt + ", quantity int)",
	}
}

// shopRows returns the same rows as shopSchema in compile_live_test.go.
func shopRows(name string) []string {
	ts := func(s string) string { // s is "YYYY-MM-DD hh:mm:ss" in UTC
		switch name {
		case "mssql":
			return "'" + s + " +00:00'"
		case "sqlite":
			return "'" + s + "+00:00'"
		case "mysql", "clickhouse":
			return "'" + s + "'"
		}
		return "'" + s + "+00'"
	}
	return []string{
		"INSERT INTO shop.customers VALUES (1, 'Astrid', 'a@example.com', 'SE', '2023-05-01'), (2, 'Bjørn 100% Pure', 'b@example.com', 'NO', '2023-06-01'), (3, 'Carla', 'c@example.com', 'IT', '2024-01-10'), (4, 'Dana', 'd@example.com', NULL, '2024-02-01')",
		fmt.Sprintf("INSERT INTO shop.orders VALUES (10, 1, 'completed', 100, %s), (11, 1, 'completed', 50, %s), (12, 2, 'cancelled', 200, %s), (13, 3, 'completed', 30, %s), (14, 4, NULL, 70, %s)",
			ts("2024-01-15 10:00:00"), ts("2024-01-31 23:30:00"), ts("2024-02-10 08:00:00"), ts("2024-03-01 12:00:00"), ts("2025-01-01 00:00:00")),
		"INSERT INTO shop.order_items VALUES (100, 10, 'apple', 2), (101, 10, 'pear', 1), (102, 11, 'apple', 5), (103, 12, 'pear', 4), (104, 14, 'apple', 1)",
	}
}

// TestEnginesLive runs the dialect runtime checks, every compile case and
// every policy case on MySQL, SQL Server, ClickHouse and SQLite, expecting
// the same rows as on PostgreSQL.
func TestEnginesLive(t *testing.T) {
	for _, e := range engines {
		t.Run(e.dialect, func(t *testing.T) {
			db := e.open(t)
			d, ok := dialect.ByName(e.dialect)
			if !ok {
				t.Fatalf("no dialect %q", e.dialect)
			}
			q := sqlQuerier{db}
			t.Run("dialect", func(t *testing.T) { dialecttest.Live(t, d, q) })

			exec(t, db, shopTables(e.dialect)...)
			exec(t, db, shopRows(e.dialect)...)
			p := compileFixture(t)
			if e.dialect == "mssql" {
				// SQL Server has no boolean expressions in SELECT; model
				// authors write the flag as a CASE.
				p.Model("orders").Dimension("big").Expr = "CASE WHEN ${amount} >= 100 THEN 1 ELSE 0 END"
			}
			run := func(t *testing.T, p *semantic.Project, query *semantic.Query, opts semantic.CompileOptions, want []string) {
				c, err := semantic.Compile(p, d, query, opts)
				if errors.Is(err, semantic.ErrInvalidQuery) && strings.Contains(err.Error(), "use UTC") {
					t.Skip(err) // no named time zones (SQLite)
				}
				if err != nil {
					t.Fatal(err)
				}
				_, rows, err := q.Query(t.Context(), c.SQL, c.Args...)
				if err != nil {
					t.Fatalf("%v\n%s", err, c.SQL)
				}
				got := make([]string, len(rows))
				for i, r := range rows {
					vals := make([]string, len(r))
					for j, v := range r {
						vals[j] = dialecttest.Normalise(v)
					}
					got[i] = strings.Join(vals, "|")
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("rows = %q, want %q\nSQL: %s\nargs: %v", got, want, c.SQL, c.Args)
				}
			}
			for name, query := range compileCases {
				t.Run(name, func(t *testing.T) {
					want := liveWant[name]
					if name == "expression_dimension" {
						// Only PostgreSQL has a boolean result type; the others return 0 or 1.
						want = []string{"1|2"}
					}
					run(t, p, query, semantic.CompileOptions{}, want)
				})
			}
			pp, ps := policyFixture(t)
			for name, c := range policyCases {
				t.Run(name, func(t *testing.T) {
					run(t, pp, c.q, semantic.CompileOptions{Policies: ps, Principal: c.who}, c.want)
				})
			}
		})
	}
}

type sqlQuerier struct{ db *sql.DB }

func (x sqlQuerier) Query(ctx context.Context, query string, args ...any) ([]string, [][]any, error) {
	rows, err := x.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, err
		}
		out = append(out, vals)
	}
	return cols, out, rows.Err()
}
