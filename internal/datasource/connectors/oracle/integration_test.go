// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package oracle_test

import (
	"context"
	"database/sql"
	"net"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/sijms/go-ora/v2"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/oracle"
	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

var server = conntest.Oracle

func TestMain(m *testing.M) {
	code := m.Run()
	server.Terminate()
	os.Exit(code)
}

func dsn(user, addr string) string {
	u := url.URL{Scheme: "oracle", User: url.UserPassword(user, conntest.OraclePassword), Host: addr, Path: "/" + conntest.OracleService}
	return u.String()
}

// Oracle has no BOOLEAN before 23ai, so the fixture uses NUMBER(1), the
// convention of most real schemas. A DATE has a time of day.
var fixture = conformance.Dialect{
	Integer: "NUMBER(18)", Float: "BINARY_DOUBLE", Decimal: "NUMBER(10,2)", String: "VARCHAR2(200)",
	Boolean: "NUMBER(1)", Date: "DATE", Timestamp: "TIMESTAMP(3)", True: "1", False: "0",
	DatePrefix: "DATE ", TimestampPrefix: "TIMESTAMP ",
}

// sleepQuery burns CPU on the server for far longer than 30 seconds
// (10^10 joined rows).
const sleepQuery = `SELECT /* kpivia-conformance-sleep */ COUNT(*) FROM (SELECT LEVEL a FROM dual CONNECT BY LEVEL <= 100000) x CROSS JOIN (SELECT LEVEL b FROM dual CONNECT BY LEVEL <= 100000) y`

func TestConformance(t *testing.T) {
	addr := server.Addr(t)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)

	admin, err := sql.Open("oracle", dsn("system", addr))
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	app, err := sql.Open("oracle", dsn(conntest.OracleUser, addr))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	for _, s := range fixture.Statements() {
		if _, err := app.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%.80s: %v", s, err)
		}
	}
	// A READ ONLY transaction cannot read a table whose definition changed
	// after the transaction's snapshot (ORA-01466), and Oracle maps SCNs to
	// time with a granularity of about three seconds, so give the fixture a
	// moment before the first query.
	time.Sleep(5 * time.Second)
	t.Cleanup(func() {
		for _, n := range []string{"kp_orders", "kp_customers", "kp_numbers", "kp_types"} {
			_, _ = app.ExecContext(context.Background(), "DROP TABLE "+n+" PURGE")
		}
	})
	conformance.Run(t, conformance.Harness{
		Connector: oracle.New(),
		Config: datasource.Config{
			Host: host, Port: port, Database: conntest.OracleService,
			Username: conntest.OracleUser, Password: conntest.OraclePassword,
			TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
		},
		Dialect:     fixture,
		Placeholder: func(n int) string { return ":" + strconv.Itoa(n) },
		SleepQuery:  sleepQuery,
		Schema:      "KPIVIA",
		// The statements are refused by Kpivia's own check, and SET
		// TRANSACTION READ WRITE would be refused too.
		SessionEscapes:       []string{"SET TRANSACTION READ WRITE", "COMMIT"},
		Expect:               map[string]datasource.Type{"b": datasource.TypeInteger, "dt": datasource.TypeTimestamp},
		ExpectValue:          map[string]any{"dt": "2024-02-29T00:00:00.000Z"},
		CaseInsensitiveNames: true,
		RunningQueries: func(ctx context.Context) (int, error) {
			var n int
			err := admin.QueryRowContext(ctx, `SELECT count(*) FROM v$session s JOIN v$sql q ON q.sql_id = s.sql_id
 WHERE s.status = 'ACTIVE' AND q.sql_text LIKE '%kpivia-conformance-sleep%' AND s.sid <> SYS_CONTEXT('USERENV', 'SID')`).Scan(&n)
			return n, err
		},
	})
}

type querier struct{ db *sql.DB }

func (x querier) Query(ctx context.Context, query string, args ...any) ([]string, [][]any, error) {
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

// TestDialectLive runs the dialect's runtime checks (identifier quoting,
// ISO weeks, month-end clamping, time zones, NULL ordering) on Oracle.
func TestDialectLive(t *testing.T) {
	addr := server.Addr(t)
	db, err := sql.Open("oracle", dsn(conntest.OracleUser, addr))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // the session settings below apply to this connection
	if _, err := db.ExecContext(t.Context(), `ALTER SESSION SET TIME_ZONE = 'UTC'
 NLS_DATE_FORMAT = 'YYYY-MM-DD HH24:MI:SS'
 NLS_TIMESTAMP_FORMAT = 'YYYY-MM-DD HH24:MI:SS.FF'
 NLS_TIMESTAMP_TZ_FORMAT = 'YYYY-MM-DD HH24:MI:SS.FF TZH:TZM'`); err != nil {
		t.Fatal(err)
	}
	d, ok := dialect.ByName("oracle")
	if !ok {
		t.Fatal("no oracle dialect")
	}
	dialecttest.Live(t, d, querier{db})
}
