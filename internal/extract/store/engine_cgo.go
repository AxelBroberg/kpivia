// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/duckdb/duckdb-go/v2"
)

const available = true

// attachment is a generation file to attach in a DuckDB instance.
type attachment struct {
	file, alias string
	key         []byte // hex; nil for unencrypted (volume) files
	readOnly    bool
}

// openInstance starts an in-memory DuckDB instance limited in memory and
// threads, attaches the files, and then locks the instance down: no file or
// network access, no configuration changes, no extension loading. The
// returned function closes it.
func (m *Manager) openInstance(ctx context.Context, files []attachment) (*sql.DB, func(), error) {
	tmp := filepath.Join(m.root.Name(), "tmp")
	if err := m.root.Mkdir("tmp", 0o700); err != nil && !isExist(err) {
		return nil, nil, fmt.Errorf("create extract temp directory: %w", err)
	}
	q := url.Values{}
	q.Set("autoinstall_known_extensions", "false")
	q.Set("autoload_known_extensions", "false")
	q.Set("allow_community_extensions", "false")
	q.Set("allow_unsigned_extensions", "false")
	q.Set("memory_limit", strconv.Itoa(m.cfg.MemoryLimitMB)+"MB")
	q.Set("threads", strconv.Itoa(m.cfg.Threads))
	q.Set("temp_directory", tmp)
	if m.cfg.ExtensionDir != "" {
		q.Set("extension_directory", m.cfg.ExtensionDir)
	}
	c, err := duckdb.NewConnector("?"+q.Encode(), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("open duckdb: %w", err)
	}
	db := sql.OpenDB(c)
	closeAll := func() { _ = db.Close(); _ = c.Close() }
	// All statements must run on one connection until the instance is
	// configured; afterwards any pooled connection sees the same settings.
	conn, err := db.Conn(ctx)
	if err != nil {
		closeAll()
		return nil, nil, err
	}
	defer conn.Close()
	var stmts []string
	switch m.cfg.Encryption {
	case EncryptionMbedTLS:
		stmts = append(stmts, "SET force_mbedtls_unsafe = 'true'")
	case EncryptionVolume:
	default:
		// OpenSSL crypto from the bundled extension; never downloaded.
		stmts = append(stmts, "LOAD httpfs")
	}
	stmts = append(stmts, "SET custom_extension_repository = ''")
	for _, f := range files {
		opts := ""
		if len(f.key) > 0 {
			opts += "ENCRYPTION_KEY '" + string(f.key) + "'" // hex: no quoting issues
		}
		if f.readOnly {
			if opts != "" {
				opts += ", "
			}
			opts += "READ_ONLY"
		}
		if opts != "" {
			opts = " (" + opts + ")"
		}
		// The path is server generated under the root; quote defensively.
		stmts = append(stmts, "ATTACH "+quote(m.path(f.file))+" AS "+f.alias+opts)
	}
	stmts = append(stmts,
		"SET enable_external_access = false",
		"SET lock_configuration = true",
	)
	for _, s := range stmts {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			closeAll()
			if s == "LOAD httpfs" {
				err = fmt.Errorf("the bundled httpfs extension could not be loaded from extension directory %q: %w", m.cfg.ExtensionDir, err)
			}
			return nil, nil, fmt.Errorf("configure extract engine: %w", redact(err, files))
		}
	}
	return db, closeAll, nil
}

// selfCheck proves that the configured encryption works by writing and
// reading an encrypted scratch database, so a misconfiguration fails at start
// instead of at the first refresh, and never silently stores plaintext.
func (m *Manager) selfCheck(ctx context.Context) error {
	if m.cfg.Encryption == EncryptionVolume {
		return nil
	}
	const name = ".selfcheck.duckdb"
	_ = m.root.Remove(name)
	defer func() { _ = m.root.Remove(name); _ = m.root.Remove(name + ".wal") }()
	key := []byte("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	db, done, err := m.openInstance(ctx, []attachment{{file: name, key: key, alias: "chk"}})
	if err != nil {
		return fmt.Errorf("extract encryption %q is unavailable: %w; the container image bundles httpfs, other installs must provide it in KPIVIA_EXTRACTS_EXTENSION_DIR, or set KPIVIA_EXTRACTS_ENCRYPTION=mbedtls or volume to accept the stated trade-off (docs/operations/extracts.md)", m.cfg.Encryption, err)
	}
	defer done()
	if _, err := db.ExecContext(ctx, "CREATE TABLE chk.t AS SELECT 1 AS x"); err != nil {
		return fmt.Errorf("extract encryption %q failed its self-check: %w", m.cfg.Encryption, err)
	}
	return nil
}
