// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package conntest starts database servers for connector integration
// tests. Integration tests are opt-in: they skip unless KPIVIA_INTEGRATION
// is set (make test-integration sets it). Servers run in Docker through
// Testcontainers, once per test binary, unless an environment variable
// points at an existing server (handy without Docker). Postgres, MySQL,
// MSSQL and ClickHouse in servers.go are the shared definitions:
//
//	KPIVIA_TEST_POSTGRES_URL  postgres://user:pass@host:port/db?sslmode=disable
//	KPIVIA_TEST_MYSQL_DSN     user:pass@tcp(host:port)/
//	KPIVIA_TEST_MSSQL_URL     sqlserver://user:pass@host:port
//	KPIVIA_TEST_CLICKHOUSE_URL clickhouse://user:pass@host:port/db
//	KPIVIA_TEST_TRINO_URL      http://host:port (needs a writable "memory" catalog)
package conntest

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/testcontainers/testcontainers-go"
)

// EnvVar enables integration tests.
const EnvVar = "KPIVIA_INTEGRATION"

// RequireIntegration skips the test unless integration tests are enabled.
func RequireIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv(EnvVar) == "" {
		t.Skipf("integration test: set %s=1 (make test-integration)", EnvVar)
	}
}

// Server is a lazily started, shared server.
type Server struct {
	// EnvVar names the variable holding an existing server's address.
	EnvVar string
	// Start starts a container and returns its address in the same form.
	Start func(ctx context.Context) (addr string, c testcontainers.Container, err error)

	once      sync.Once
	addr      string
	container testcontainers.Container
	err       error
}

// Addr returns the server address, starting it on first use.
func (s *Server) Addr(t *testing.T) string {
	t.Helper()
	RequireIntegration(t)
	s.once.Do(func() {
		if v := os.Getenv(s.EnvVar); v != "" {
			s.addr = v
			return
		}
		s.addr, s.container, s.err = s.Start(context.Background())
	})
	if s.err != nil {
		t.Fatalf("start server: %v", s.err)
	}
	return s.addr
}

// Terminate stops the container, if one was started; call it from TestMain.
func (s *Server) Terminate() {
	if s.container != nil {
		_ = testcontainers.TerminateContainer(s.container)
	}
}
