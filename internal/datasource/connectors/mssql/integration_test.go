package mssql_test

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/microsoft/go-mssqldb"
	"github.com/testcontainers/testcontainers-go"
	tcmssql "github.com/testcontainers/testcontainers-go/modules/mssql"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/mssql"
	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
)

const password = "Kpivia-Test-1234"

var server = &conntest.Server{
	EnvVar: "KPIVIA_TEST_MSSQL_URL",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := tcmssql.Run(ctx, "mcr.microsoft.com/mssql/server:2022-latest",
			tcmssql.WithAcceptEULA(), tcmssql.WithPassword(password))
		if err != nil {
			return "", c, err
		}
		host, err := c.Host(ctx)
		if err != nil {
			return "", c, err
		}
		port, err := c.MappedPort(ctx, "1433/tcp")
		if err != nil {
			return "", c, err
		}
		u := url.URL{Scheme: "sqlserver", User: url.UserPassword("sa", password), Host: net.JoinHostPort(host, port.Port())}
		return u.String(), c, nil
	},
}

func TestMain(m *testing.M) {
	code := m.Run()
	server.Terminate()
	os.Exit(code)
}

var dialect = conformance.Dialect{
	Qualifier: "kp.",
	Integer:   "BIGINT", Float: "FLOAT", Decimal: "DECIMAL(10,2)", String: "NVARCHAR(200)",
	Boolean: "BIT", Date: "DATE", Timestamp: "DATETIME2(3)", True: "1", False: "0", StringPrefix: "N",
}

const sleepQuery = "WAITFOR DELAY '00:00:30' /* kpivia-conformance-sleep */"

type fixtureDB struct {
	base  *url.URL
	admin *sql.DB // server-wide
	db    *sql.DB // the fixture database
	name  string
}

func (f fixtureDB) config() datasource.Config {
	port, _ := strconv.Atoi(f.base.Port())
	pw, _ := f.base.User.Password()
	return datasource.Config{
		Host: f.base.Hostname(), Port: port, Database: f.name, Username: f.base.User.Username(), Password: pw,
		TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
	}
}

// newFixture creates a fresh database holding the conformance tables.
func newFixture(t *testing.T) fixtureDB {
	t.Helper()
	base, err := url.Parse(server.Addr(t))
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("sqlserver", base.String()+"?encrypt=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("kp_conf_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(),
			"ALTER DATABASE "+name+" SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE "+name)
	})
	db, err := sql.Open("sqlserver", base.String()+"?encrypt=disable&database="+name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, s := range append([]string{"CREATE SCHEMA kp"}, dialect.Statements()...) {
		if _, err := db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%.80s: %v", s, err)
		}
	}
	return fixtureDB{base: base, admin: admin, db: db, name: name}
}

func TestConformance(t *testing.T) {
	f := newFixture(t)
	conformance.Run(t, conformance.Harness{
		Connector:   mssql.New(),
		Config:      f.config(),
		Dialect:     dialect,
		Placeholder: func(n int) string { return "@p" + strconv.Itoa(n) },
		SleepQuery:  sleepQuery,
		Schema:      "kp",
		RunningQueries: func(ctx context.Context) (int, error) {
			var n int
			err := f.admin.QueryRowContext(ctx,
				`SELECT count(*) FROM sys.dm_exec_requests r CROSS APPLY sys.dm_exec_sql_text(r.sql_handle) t
				 WHERE t.text LIKE '%kpivia-conformance-sleep%' AND r.session_id <> @@SPID`).Scan(&n)
			return n, err
		},
	})
}

func TestWritesAreRolledBack(t *testing.T) {
	f := newFixture(t)
	src, err := datasource.Open(t.Context(), mssql.New(), f.config(), datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	for _, stmt := range []string{
		"INSERT INTO kp.kp_customers (id, name) VALUES (99, N'Mallory'); SELECT 1 AS x",
		"DELETE FROM kp.kp_customers; SELECT 1 AS x",
		"UPDATE kp.kp_customers SET name = N'x'",
	} {
		rs, err := src.Query(t.Context(), datasource.Query{SQL: stmt})
		if err == nil {
			for rs.Next() {
			}
			_ = rs.Close()
		}
	}
	var n int
	if err := f.db.QueryRowContext(t.Context(), "SELECT count(*) FROM kp.kp_customers WHERE name IN (N'Ada', N'Linus', N'Grace')").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("writes survived: %d original customers left, want 3", n)
	}
}
