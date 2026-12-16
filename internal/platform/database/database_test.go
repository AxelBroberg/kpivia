// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package database_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

var discard = slog.New(slog.DiscardHandler)

func dbConfig(url string) config.Database {
	c := config.Default().Database
	c.URL = url
	return c
}

func TestPoolConfig(t *testing.T) {
	c := dbConfig("postgres://kpivia:pw@db.example.com:6543/meta")
	c.MaxConns, c.MinConns = 7, 2
	c.StatementTimeout = 1500 * time.Millisecond
	pc, err := database.PoolConfig(c)
	if err != nil {
		t.Fatal(err)
	}
	if pc.MaxConns != 7 || pc.MinConns != 2 {
		t.Errorf("conns = %d/%d", pc.MaxConns, pc.MinConns)
	}
	rp := pc.ConnConfig.RuntimeParams
	if rp["statement_timeout"] != "1500" || rp["application_name"] != "kpivia" {
		t.Errorf("runtime params = %v", rp)
	}
	if pc.ConnConfig.TLSConfig == nil || pc.ConnConfig.TLSConfig.InsecureSkipVerify {
		t.Error("default sslmode must verify the server certificate")
	}
	if pc.ConnConfig.TLSConfig.ServerName != "db.example.com" {
		t.Errorf("ServerName = %q", pc.ConnConfig.TLSConfig.ServerName)
	}
	desc := database.Describe(pc.ConnConfig)
	if desc != "kpivia@db.example.com:6543/meta (tls)" {
		t.Errorf("Describe = %q", desc)
	}

	c.StatementTimeout = 0
	c.URL = "postgres://u@h/d?application_name=custom&sslmode=disable"
	pc, err = database.PoolConfig(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pc.ConnConfig.RuntimeParams["statement_timeout"]; ok {
		t.Error("zero statement timeout must not be set")
	}
	if pc.ConnConfig.RuntimeParams["application_name"] != "custom" || pc.ConnConfig.TLSConfig != nil {
		t.Errorf("got %v, tls %v", pc.ConnConfig.RuntimeParams, pc.ConnConfig.TLSConfig)
	}
}

func TestPoolConfigErrorHidesPassword(t *testing.T) {
	for _, dsn := range []string{
		"postgres://u:s3cret@db/x?connect_timeout=abc",
		"host=db password=s3cret connect_timeout=abc",
	} {
		_, err := database.PoolConfig(dbConfig(dsn))
		if err == nil {
			t.Fatalf("%q: want error", dsn)
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("error leaks password: %v", err)
		}
	}
}

func TestMigrationConnConfigPrefersMigrateURL(t *testing.T) {
	c := dbConfig("postgres://app@db/kpivia")
	c.MigrateURL = "postgres://owner@db/kpivia?sslmode=disable"
	cc, err := database.MigrationConnConfig(c)
	if err != nil {
		t.Fatal(err)
	}
	if cc.User != "owner" || cc.TLSConfig != nil {
		t.Errorf("user %q tls %v", cc.User, cc.TLSConfig)
	}
	if _, ok := cc.RuntimeParams["statement_timeout"]; ok {
		t.Error("migrations must not have a statement timeout")
	}
}

func TestConnectNoURL(t *testing.T) {
	if _, err := database.Connect(t.Context(), config.Default().Database, discard); !errors.Is(err, database.ErrNoURL) {
		t.Fatalf("err = %v", err)
	}
}

func TestConnectUnreachableFailsFast(t *testing.T) {
	// Port 1 on loopback refuses connections immediately.
	c := dbConfig("postgres://kpivia:s3cret@127.0.0.1:1/kpivia?sslmode=disable")
	c.StartupTimeout = 600 * time.Millisecond
	start := time.Now()
	_, err := database.Connect(t.Context(), c, discard)
	if err == nil {
		t.Fatal("want error")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %s", d)
	}
	msg := err.Error()
	for _, want := range []string{"unreachable", "127.0.0.1:1/kpivia", "KPIVIA_DATABASE_STARTUP_TIMEOUT"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, "s3cret") {
		t.Errorf("error leaks password: %v", err)
	}
	if strings.Contains(msg, "(1 attempts") {
		t.Errorf("expected retries within the startup window: %v", err)
	}
}

func TestConnectHonoursCancellation(t *testing.T) {
	c := dbConfig("postgres://u@127.0.0.1:1/x?sslmode=disable")
	c.StartupTimeout = time.Hour
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := database.Connect(ctx, c, discard); err == nil {
		t.Fatal("want error")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %s", d)
	}
}

func TestConnectTLSRefusedFailsImmediately(t *testing.T) {
	// A listener that answers the SSLRequest with 'N' (no TLS), like a
	// PostgreSQL server without TLS configured.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 8)
			_, _ = io.ReadFull(c, buf)
			_, _ = c.Write([]byte("N"))
			_ = c.Close()
		}
	}()
	c := dbConfig("postgres://u@" + ln.Addr().String() + "/x") // default verify-full
	c.StartupTimeout = time.Hour
	_, err = database.Connect(t.Context(), c, discard)
	if err == nil || !strings.Contains(err.Error(), "TLS connection failed") || !strings.Contains(err.Error(), "sslmode") {
		t.Fatalf("err = %v", err)
	}
}
