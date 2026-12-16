// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package mysql_test

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	gomysql "github.com/go-sql-driver/mysql"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/mysql"
	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
)

var server = conntest.MySQL

func TestMain(m *testing.M) {
	code := m.Run()
	server.Terminate()
	os.Exit(code)
}

var dialect = conformance.Dialect{
	Integer: "BIGINT", Float: "DOUBLE", Decimal: "DECIMAL(10,2)", String: "VARCHAR(200)",
	Boolean: "BOOLEAN", Date: "DATE", Timestamp: "DATETIME(3)", True: "TRUE", False: "FALSE",
	TableSuffix: " CHARACTER SET utf8mb4",
}

const sleepQuery = "SELECT SLEEP(30) /* kpivia-conformance-sleep */"

func TestConformance(t *testing.T) {
	dsn, err := gomysql.ParseDSN(server.Addr(t))
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("mysql", dsn.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("kp_conf_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name+" CHARACTER SET utf8mb4"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+name) })
	dbDSN := *dsn
	dbDSN.DBName = name
	db, err := sql.Open("mysql", dbDSN.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range dialect.Statements() {
		if _, err := db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%.80s: %v", s, err)
		}
	}
	host, portStr, _ := net.SplitHostPort(dsn.Addr)
	port, _ := strconv.Atoi(portStr)
	conformance.Run(t, conformance.Harness{
		Connector: mysql.New(),
		Config: datasource.Config{
			Limits: datasource.Limits{MaxOpenConns: 1}, // escapes and writes share a session
			Host:   host, Port: port, Database: name, Username: dsn.User, Password: dsn.Passwd,
			TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
		},
		Dialect:     dialect,
		Placeholder: func(int) string { return "?" },
		SleepQuery:  sleepQuery,
		Schema:      name,
		SessionEscapes: []string{
			"SET SESSION TRANSACTION READ WRITE",
			"SET SESSION transaction_read_only = 0",
			"COMMIT",
		},
		// MySQL's BOOLEAN is TINYINT(1).
		Expect: map[string]datasource.Type{"b": datasource.TypeInteger},
		RunningQueries: func(ctx context.Context) (int, error) {
			var n int
			err := admin.QueryRowContext(ctx,
				`SELECT count(*) FROM information_schema.PROCESSLIST
				 WHERE COMMAND = 'Query' AND INFO LIKE '%kpivia-conformance-sleep%' AND ID <> CONNECTION_ID()`).Scan(&n)
			return n, err
		},
	})
}
