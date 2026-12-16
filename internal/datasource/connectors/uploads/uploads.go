// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package uploads is the connector for files uploaded into Kpivia (CSV,
// Excel, Parquet). Each data source of this kind owns a directory inside
// the server's data directory (Config.Database names it). Package
// internal/datasource/uploads loads files into it; this connector only
// reads.
//
// Layout of a source directory:
//
//	CURRENT                     name of the live database file
//	data-<32 hex>.duckdb        DuckDB database, one table per upload
//	.staging/                   files being loaded
//
// A load writes a new database file and then replaces CURRENT atomically,
// so readers see either the old or the new state, never a partial one.
// Kpivia bumps the data source's version afterwards, which makes every
// server process reopen the source on the new file.
//
// Queries run on the live file through the DuckDB connector's read-only,
// sandboxed configuration.
package uploads

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/duckdb"
)

// Kind is the connector kind.
const Kind datasource.Kind = "uploads"

// Layout names.
const (
	CurrentName = "CURRENT"
	StagingDir  = ".staging"
)

// dataFile matches database file names written by the loader.
var dataFile = regexp.MustCompile(`^data-[0-9a-f]{32}\.duckdb$`)

// IsDataFile reports whether name is a database file name of the layout.
func IsDataFile(name string) bool { return dataFile.MatchString(name) }

// Connector implements datasource.Connector for uploaded files.
type Connector struct{}

// New returns the uploads connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	info := duckdb.New().Info()
	return datasource.Info{
		Kind:         Kind,
		DisplayName:  "Uploaded files",
		Dialect:      info.Dialect,
		Capabilities: datasource.Capabilities{ReadOnly: true, Cancel: true, Schemas: true},
		Options:      info.Options,
	}
}

// Dir resolves a source's directory inside dataDir. The directory need
// not exist yet; if it does, symlinks must not lead outside dataDir.
func Dir(dataDir, name string) (string, error) {
	if dataDir == "" {
		return "", fmt.Errorf("%w: uploads need a data directory (KPIVIA_DATA_DIR)", datasource.ErrInvalidConfig)
	}
	if name == "" || !filepath.IsLocal(name) || strings.HasPrefix(filepath.Base(name), ".") {
		return "", fmt.Errorf("%w: database must be a folder name inside the data directory, such as \"uploads/sales\"",
			datasource.ErrInvalidConfig)
	}
	root, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return "", fmt.Errorf("%w: data directory: %w", datasource.ErrInvalidConfig, err)
	}
	dir := filepath.Join(root, name)
	full, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return dir, nil
	}
	if err != nil {
		return "", fmt.Errorf("%w: uploads folder: %w", datasource.ErrInvalidConfig, err)
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%w: uploads folder must be inside the data directory", datasource.ErrInvalidConfig)
	}
	return full, nil
}

// Current returns the live database file name in dir, or "" when nothing
// has been uploaded yet.
func Current(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	b, err := fs.ReadFile(root.FS(), CurrentName)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(b))
	if !IsDataFile(name) {
		return "", fmt.Errorf("uploads folder: %s names no database file", CurrentName)
	}
	return name, nil
}

// Open implements datasource.Connector.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	dir, err := Dir(env.DataDir, cfg.Database)
	if err != nil {
		return nil, err
	}
	cur, err := Current(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	if cur == "" {
		return empty{}, nil
	}
	return duckdb.OpenFile(filepath.Join(dir, cur), cfg)
}

// errNoTables is returned for queries before the first upload.
var errNoTables = errors.New("no files have been uploaded to this data source yet")

// empty is a source without uploads.
type empty struct{}

func (empty) Ping(context.Context) error { return nil }

func (empty) Introspect(context.Context, datasource.Scope) (*datasource.Schema, error) {
	return &datasource.Schema{}, nil
}

func (empty) Query(context.Context, datasource.Query) (datasource.ResultStream, error) {
	return nil, errNoTables
}

func (empty) Close() error { return nil }
