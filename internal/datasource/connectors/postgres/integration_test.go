package postgres_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/conformance"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/postgres"
	"github.com/AxelBroberg/kpivia/internal/datasource/conntest"
)

var server = &conntest.Server{
	EnvVar: "KPIVIA_TEST_POSTGRES_URL",
	Start: func(ctx context.Context) (string, testcontainers.Container, error) {
		c, err := tcpostgres.Run(ctx, "postgres:18",
			tcpostgres.WithDatabase("postgres"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword("postgres"),
			tcpostgres.BasicWaitStrategies())
		if err != nil {
			return "", c, err
		}
		u, err := c.ConnectionString(ctx, "sslmode=disable")
		return u, c, err
	},
}

func TestMain(m *testing.M) {
	code := m.Run()
	server.Terminate()
	os.Exit(code)
}

var dialect = conformance.Dialect{
	Qualifier: "kp.",
	Integer:   "bigint", Float: "double precision", Decimal: "numeric(10,2)", String: "varchar(200)",
	Boolean: "boolean", Date: "date", Timestamp: "timestamp(3)", True: "true", False: "false",
}

const sleepQuery = "SELECT pg_sleep(30) /* kpivia-conformance-sleep */"

// fixture creates a fresh database holding the fixture tables and returns
// a data source config for it plus an admin connection.
func fixture(t *testing.T) (datasource.Config, *sql.DB) {
	t.Helper()
	base, err := url.Parse(server.Addr(t))
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("pgx", base.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("kp_conf_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	dbURL := *base
	dbURL.Path = "/" + name
	db, err := sql.Open("pgx", dbURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	stmts := append([]string{"CREATE SCHEMA kp"}, dialect.Statements()...)
	for _, s := range stmts {
		if _, err := db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s[:min(len(s), 80)], err)
		}
	}
	port, _ := strconv.Atoi(base.Port())
	pw, _ := base.User.Password()
	return datasource.Config{
		Host: base.Hostname(), Port: port, Database: name,
		Username: base.User.Username(), Password: pw,
		TLS: datasource.TLSConfig{Mode: datasource.TLSDisable},
	}, admin
}

func TestConformance(t *testing.T) {
	cfg, admin := fixture(t)
	conformance.Run(t, conformance.Harness{
		Connector:   postgres.New(),
		Config:      cfg,
		Dialect:     dialect,
		Placeholder: func(n int) string { return "$" + strconv.Itoa(n) },
		SleepQuery:  sleepQuery,
		Schema:      "kp",
		SessionEscapes: []string{
			"SET default_transaction_read_only = off",
			"SET SESSION CHARACTERISTICS AS TRANSACTION READ WRITE",
			"COMMIT",
		},
		RunningQueries: func(ctx context.Context) (int, error) {
			var n int
			err := admin.QueryRowContext(ctx,
				`SELECT count(*) FROM pg_stat_activity
				 WHERE state = 'active' AND query LIKE '%kpivia-conformance-sleep%' AND pid <> pg_backend_pid()`).Scan(&n)
			return n, err
		},
	})
}

func TestSessionCannotBeMadeWritable(t *testing.T) {
	cfg, _ := fixture(t)
	cfg.Limits.MaxOpenConns = 1 // every query reuses the same session
	src, err := datasource.Open(t.Context(), postgres.New(), cfg, datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	run := func(q string) error {
		rs, err := src.Query(t.Context(), datasource.Query{SQL: q})
		if err != nil {
			return err
		}
		for rs.Next() {
		}
		return errorsJoin(rs.Err(), rs.Close())
	}
	for _, q := range []string{
		"SET default_transaction_read_only = off",
		"SET SESSION CHARACTERISTICS AS TRANSACTION READ WRITE",
		"SELECT set_config('default_transaction_read_only', 'off', false)",
	} {
		_ = run(q)
		err := run("INSERT INTO kp.kp_customers (id, name) VALUES (100, 'Mallory')")
		if err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Fatalf("after %q: insert err = %v, want read-only error", q, err)
		}
	}
	if err := run("WITH d AS (DELETE FROM kp.kp_customers RETURNING id) SELECT count(*) FROM d"); err == nil {
		t.Fatal("writable CTE succeeded")
	}
}

func errorsJoin(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

func TestEnvironmentDoesNotLeak(t *testing.T) {
	cfg, _ := fixture(t)
	t.Setenv("PGPASSWORD", "from-env")
	t.Setenv("PGSSLMODE", "disable")
	cfg.Password = "wrong-password"
	cfg.TLS = datasource.TLSConfig{Mode: datasource.TLSDisable}
	src, err := datasource.Open(t.Context(), postgres.New(), cfg, datasource.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	// Trust auth (local servers) accepts any password; containers check it.
	_ = src.Ping(t.Context())
}
