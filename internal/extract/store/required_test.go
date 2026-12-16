// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package store_test

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// TestDockerfileDuckDBVersionMatchesEngine keeps the httpfs version bundled
// into the image equal to the embedded engine's version.
func TestDockerfileDuckDBVersionMatchesEngine(t *testing.T) {
	b, err := os.ReadFile("../../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^ARG DUCKDB_VERSION=(\S+)$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("Dockerfile has no ARG DUCKDB_VERSION")
	}
	c, err := duckdb.NewConnector("", nil)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(c)
	defer db.Close()
	var v string
	if err := db.QueryRowContext(t.Context(), "SELECT version()").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if string(m[1]) != v {
		t.Fatalf("Dockerfile bundles DuckDB extensions for %s but the engine is %s: bump ARG DUCKDB_VERSION", m[1], v)
	}
}

// installHTTPFS downloads httpfs into a fresh extension directory the way the
// image build does. Only CI (KPIVIA_TEST_HTTPFS=1) has network access.
func installHTTPFS(t *testing.T) string {
	t.Helper()
	if os.Getenv("KPIVIA_TEST_HTTPFS") != "1" {
		t.Skip("set KPIVIA_TEST_HTTPFS=1 (needs network) to test the required encryption mode")
	}
	dir := t.TempDir()
	q := url.Values{}
	q.Set("extension_directory", dir)
	c, err := duckdb.NewConnector("?"+q.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(c)
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "INSTALL httpfs"); err != nil {
		t.Fatalf("install httpfs: %v", err)
	}
	return dir
}

func TestRequiredModeEncryptsWithBundledHTTPFS(t *testing.T) {
	ext := installHTTPFS(t)
	m, dir, _ := newManager(t, func(c *store.Config) {
		c.Encryption = store.EncryptionRequired
		c.ExtensionDir = ext
	})
	g := build(t, m, newExtract(t, m), 5)
	if g.Encryption != "native" {
		t.Fatalf("mode: %s", g.Encryption)
	}
	file := filepath.Join(dir, g.ID.String()+".duckdb")
	if b, _ := os.ReadFile(file); strings.Contains(string(b), "secret-marker-value") {
		t.Fatal("plaintext found in generation file")
	}
	r, err := m.OpenPromoted(t.Context(), g.ExtractID)
	if err != nil || read(t, r) != 5 {
		t.Fatalf("read: %v", err)
	}
	r.Close()

	// Without the key (and with a wrong one) the file cannot be opened.
	c, err := duckdb.NewConnector("", nil)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(c)
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "ATTACH '"+file+"' AS nokey (READ_ONLY)"); err == nil {
		t.Fatal("opened without key")
	}
	wrong := strings.Repeat("ab", 32)
	if _, err := db.ExecContext(t.Context(), "ATTACH '"+file+"' AS wrongkey (ENCRYPTION_KEY '"+wrong+"', READ_ONLY)"); err == nil {
		t.Fatal("opened with the wrong key")
	}
}

func TestRequiredModeFailsClosedWithoutBundledExtension(t *testing.T) {
	db := pgtest.New(t)
	kr, _ := crypto.ParseKeyring("k1:" + strings.Repeat("A", 43) + "=")
	missing := filepath.Join(t.TempDir(), "no-extensions")
	_, err := store.New(store.Config{
		Dir: filepath.Join(t.TempDir(), "x"), QuotaBytes: 1, MaxExtractBytes: 1, MemoryLimitMB: 128, Threads: 1, ExtensionDir: missing,
	}, db.Pool, crypto.NewService(kr), audit.Nop{})
	if err == nil {
		t.Fatal("started without httpfs")
	}
	if !strings.Contains(err.Error(), missing) || !strings.Contains(err.Error(), "KPIVIA_EXTRACTS_ENCRYPTION") {
		t.Fatalf("error should name the directory and the opt-outs: %v", err)
	}
}
