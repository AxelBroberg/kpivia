// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package duckdb connects Kpivia to DuckDB database files inside the
// server's data directory, through the embedded DuckDB library (cgo).
//
// Files are opened with access_mode = READ_ONLY. External access is
// disabled (no reading other files, URLs or object stores, no ATTACH, no
// extension installs or loads beyond the bundled ones) and the
// configuration is locked, so SQL cannot re-enable any of it. Cancelling a
// query interrupts it.
package duckdb

import (
	"strconv"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// Kind is the connector kind.
const Kind datasource.Kind = "duckdb"

// Option keys.
const (
	OptionMemoryLimit = "memory_limit"
	OptionThreads     = "threads"
)

// Defaults keep one source from starving the server.
const (
	DefaultMemoryLimit = "1GB"
	DefaultThreads     = 4
)

// Connector implements datasource.Connector for DuckDB files.
type Connector struct{}

// New returns the DuckDB connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "DuckDB",
		Dialect:     "duckdb",
		Capabilities: datasource.Capabilities{
			ReadOnly: true, Cancel: true, Schemas: true, ForeignKeys: true,
		},
		Options: []datasource.Option{
			{Key: OptionMemoryLimit, Description: "DuckDB memory_limit for this source (default " + DefaultMemoryLimit + ")"},
			{Key: OptionThreads, Description: "worker threads for this source (default " + strconv.Itoa(DefaultThreads) + ")"},
		},
	}
}
