// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package pgtest runs integration tests against a real PostgreSQL server in
// Docker, started with Testcontainers.
//
// The server starts lazily, at most once per test binary (that is, once per
// package), and the embedded migrations are applied once to a template
// database. Every call to New then creates a fresh database from that
// template, so tests are isolated from each other and may run in parallel.
//
// Integration tests are opt-in so that `go test ./...` needs no Docker: they
// skip unless KPIVIA_INTEGRATION=1 is set, which `make test-integration`
// does. When the variable is set and Docker is unavailable, tests fail.
//
// Where Docker is not available (some sandboxes), set KPIVIA_TEST_DATABASE_URL
// to a superuser DSN of an existing PostgreSQL server's maintenance database,
// for example postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable;
// the tests then create and drop their databases there instead.
//
// Use it from a package's tests like this:
//
//	func TestMain(m *testing.M) { pgtest.Main(m) }
//
//	func TestSomething(t *testing.T) {
//		db := pgtest.New(t)
//		_, err := db.Pool.Exec(t.Context(), "SELECT 1")
//		...
//	}
package pgtest

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
)

// Image is the PostgreSQL image used for integration tests.
const Image = "postgres:18"

// ImageMirrorEnvVar names a registry mirror of Docker Hub (for example
// "mirror.gcr.io") through which test images are pulled. CI sets it to stay
// within Docker Hub's pull quota; local runs leave it unset.
const ImageMirrorEnvVar = "KPIVIA_TEST_IMAGE_MIRROR"

// MirrorImage rewrites a Docker Hub image reference to pull through the
// mirror named by ImageMirrorEnvVar. References to other registries, and all
// references when the variable is unset, are returned unchanged.
func MirrorImage(ref string) string {
	mirror := os.Getenv(ImageMirrorEnvVar)
	if mirror == "" {
		return ref
	}
	first, _, hasSlash := strings.Cut(ref, "/")
	switch {
	case !hasSlash:
		return mirror + "/library/" + ref
	case strings.ContainsAny(first, ".:") || first == "localhost":
		return ref
	default:
		return mirror + "/" + ref
	}
}

// EnvVar enables integration tests when set to a non-empty value.
const EnvVar = "KPIVIA_INTEGRATION"

// ServerEnvVar optionally names an existing server to use instead of Docker.
const ServerEnvVar = "KPIVIA_TEST_DATABASE_URL"

const templateDB = "kpivia_template"

// DB is an isolated, migrated database for one test.
type DB struct {
	// Name is the database name.
	Name string
	// URL is a DSN for the database (superuser, sslmode=disable).
	URL string
	// Pool is connected to the database and closed when the test ends.
	Pool *pgxpool.Pool
}

// Config returns a database configuration pointing at the test database,
// with the production defaults otherwise.
func (d *DB) Config() config.Database {
	c := config.Default().Database
	c.URL = d.URL
	c.StartupTimeout = 0
	return c
}

// NewUser inserts an active user with a unique email and returns its ID,
// for tests that need a principal without going through internal/auth.
func (d *DB) NewUser(t testing.TB) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := d.Pool.Exec(t.Context(),
		`INSERT INTO users (id, email, display_name, status) VALUES ($1, $2, $3, 'active')`,
		id, "user-"+id.String()+"@example.test", "Test user "+id.String()[:8]); err != nil {
		t.Fatalf("pgtest: create user: %v", err)
	}
	return id
}

type server struct {
	container *tcpostgres.PostgresContainer
	baseURL   *url.URL // points at the "postgres" maintenance database
}

var (
	startOnce sync.Once
	srv       *server
	startErr  error
	createMu  sync.Mutex
	seq       atomic.Int64
)

// Enabled reports whether integration tests should run.
func Enabled() bool { return os.Getenv(EnvVar) != "" }

// Skip skips t unless integration tests are enabled.
func Skip(t testing.TB) {
	t.Helper()
	if !Enabled() {
		t.Skipf("integration test: needs Docker; run `make test-integration` or set %s=1", EnvVar)
	}
}

// Main runs the tests and terminates the container afterwards. Call it from
// TestMain in every package that uses New. cleanup runs after the tests,
// for example to stop other test servers.
func Main(m *testing.M, cleanup ...func()) {
	code := m.Run()
	for _, f := range cleanup {
		f()
	}
	if srv != nil && srv.container == nil {
		srv.dropTemplate()
	}
	if srv != nil && srv.container != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if err := testcontainers.TerminateContainer(srv.container, testcontainers.StopContext(ctx)); err != nil {
			fmt.Fprintf(os.Stderr, "pgtest: terminate container: %v\n", err)
		}
		cancel()
	}
	os.Exit(code)
}

// New returns a fresh database with all migrations applied. It skips the
// test unless integration tests are enabled.
func New(t testing.TB) *DB {
	t.Helper()
	return newDB(t, templateName())
}

// NewEmpty returns a fresh database without any migrations, for testing the
// migrations themselves.
func NewEmpty(t testing.TB) *DB {
	t.Helper()
	return newDB(t, "template0")
}

func newDB(t testing.TB, template string) *DB {
	t.Helper()
	Skip(t)
	s := start(t)

	name := fmt.Sprintf("test_%d_%d", os.Getpid(), seq.Add(1))
	admin := s.connect(t, "postgres")
	createMu.Lock()
	_, err := admin.Exec(t.Context(), fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, template))
	createMu.Unlock()
	_ = admin.Close(context.Background())
	if err != nil {
		t.Fatalf("pgtest: create database: %v", err)
	}
	t.Cleanup(func() {
		c := s.connect(t, "postgres")
		defer func() { _ = c.Close(context.Background()) }()
		if _, err := c.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("pgtest: drop database: %v", err)
		}
	})

	db := &DB{Name: name, URL: s.url(name)}
	pool, err := pgxpool.New(t.Context(), db.URL)
	if err != nil {
		t.Fatalf("pgtest: %v", err)
	}
	t.Cleanup(pool.Close)
	db.Pool = pool
	return db
}

func start(t testing.TB) *server {
	t.Helper()
	startOnce.Do(func() { srv, startErr = startServer() })
	if startErr != nil {
		t.Fatalf("pgtest: start PostgreSQL in Docker (%s is set): %v", EnvVar, startErr)
	}
	return srv
}

func startServer() (*server, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if dsn := os.Getenv(ServerEnvVar); dsn != "" {
		u, err := url.Parse(dsn)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid URL", ServerEnvVar)
		}
		s := &server{baseURL: u}
		return s, s.prepareTemplate(ctx)
	}
	c, err := tcpostgres.Run(ctx, MirrorImage(Image),
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		if c != nil {
			_ = testcontainers.TerminateContainer(c)
		}
		return nil, err
	}
	s := &server{container: c}
	dsn, err := c.ConnectionString(ctx, "sslmode=disable")
	if err == nil {
		s.baseURL, err = url.Parse(dsn)
	}
	if err == nil {
		err = s.prepareTemplate(ctx)
	}
	if err != nil {
		_ = testcontainers.TerminateContainer(c)
		return nil, err
	}
	return s, nil
}

// prepareTemplate creates the template database and migrates it.
func (s *server) prepareTemplate(ctx context.Context) error {
	admin, err := pgx.Connect(ctx, s.url("postgres"))
	if err != nil {
		return err
	}
	defer func() { _ = admin.Close(context.Background()) }()
	// A shared server may hold a template from an earlier run, possibly
	// with other migrations; each test binary builds its own.
	tmpl := templateName()
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+tmpl); err != nil {
		return err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+tmpl); err != nil {
		return err
	}

	cfg := config.Default().Database
	cfg.URL = s.url(tmpl)
	cc, err := database.MigrationConnConfig(cfg)
	if err != nil {
		return err
	}
	m, err := database.NewMigrator(cc, slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	_, err = m.Up(ctx)
	if cerr := m.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("migrate template: %w", err)
	}
	_, err = admin.Exec(ctx, "ALTER DATABASE "+tmpl+" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false")
	return err
}

// templateName is per process, so that packages tested in parallel against
// one shared server do not collide.
func templateName() string { return fmt.Sprintf("%s_%d", templateDB, os.Getpid()) }

func (s *server) url(dbName string) string {
	u := *s.baseURL
	u.Path = "/" + dbName
	return u.String()
}

func (s *server) connect(t testing.TB, dbName string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(context.Background(), s.url(dbName))
	if err != nil {
		t.Fatalf("pgtest: connect: %v", err)
	}
	return c
}

// dropTemplate removes this process's template from a shared server.
func (s *server) dropTemplate() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, s.url("postgres"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: drop template: %v\n", err)
		return
	}
	defer func() { _ = admin.Close(context.Background()) }()
	tmpl := templateName()
	_, err = admin.Exec(ctx, "ALTER DATABASE "+tmpl+" WITH IS_TEMPLATE false")
	if err == nil {
		_, err = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+tmpl)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: drop template: %v\n", err)
	}
}
