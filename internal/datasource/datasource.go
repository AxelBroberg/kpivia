// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"context"
	"log/slog"
	"net"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/memory"
)

// Kind identifies a connector implementation, for example "postgres". It is
// stored with each data source and must never change for a connector.
type Kind string

// Connector creates connections to one kind of data source. Implementations
// are stateless and safe for concurrent use; register them in a Registry.
type Connector interface {
	// Info describes the connector: display name, SQL dialect,
	// capabilities and the connector-specific options it accepts.
	Info() Info
	// Open validates cfg and opens a connection pool to the source. It
	// should not fail merely because the source is unreachable; callers use
	// Conn.Ping for that ("test connection").
	Open(ctx context.Context, cfg Config, env Env) (Conn, error)
}

// Info describes a connector.
type Info struct {
	Kind        Kind
	DisplayName string
	// Dialect names the SQL dialect (see internal/semantic) used to compile
	// queries for this source, for example "postgres" or "mysql".
	Dialect      string
	Capabilities Capabilities
	// Options lists the connector-specific keys accepted in Config.Options.
	Options []Option
	// DefaultPort is used when Config.Port is zero; zero for file-based
	// connectors.
	DefaultPort int
}

// Capabilities says which SDK features a connector supports. The
// conformance suite checks every capability a connector declares.
type Capabilities struct {
	// Network is true for connectors that reach a server over the network;
	// false for embedded or file-based ones (SQLite, DuckDB).
	Network bool
	// TLS: the connector honours Config.TLS.
	TLS bool
	// SSHTunnel: the connector dials through Env.Dialer, so SSH tunnels and
	// the egress policy apply.
	SSHTunnel bool
	// ReadOnly: sessions are opened read-only and writes are rejected by
	// the engine itself.
	ReadOnly bool
	// Cancel: cancelling the query context stops the query at the source.
	Cancel bool
	// Schemas: the engine has namespaces (schemas) between database and
	// table.
	Schemas bool
	// ForeignKeys: introspection reports foreign keys.
	ForeignKeys bool
}

// Option describes a connector-specific configuration key.
type Option struct {
	Key         string
	Description string
	// Secret options are encrypted at rest like passwords and never
	// returned by the API.
	Secret bool
}

// Env carries the server-provided collaborators a connector may use.
type Env struct {
	// Dialer must be used for every outbound network connection. It
	// enforces the egress policy and routes through an SSH tunnel when one
	// is configured. Never nil when passed by Kpivia.
	Dialer Dialer
	// Logger is scoped to the data source. Never log credentials, query
	// text arguments or result values.
	Logger *slog.Logger
	// Allocator is used for Arrow buffers; nil means the Go allocator.
	Allocator memory.Allocator
	// DataDir is a directory the connector may use for local files
	// (embedded engines); empty when none is configured.
	DataDir string
}

// Dialer opens network connections on behalf of a connector.
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

// Conn is an open connection pool to one data source. It is safe for
// concurrent use.
type Conn interface {
	// Ping verifies that the source is reachable and the credentials work.
	Ping(ctx context.Context) error
	// Introspect lists the tables, views and columns visible to the
	// connection, optionally limited by scope.
	Introspect(ctx context.Context, scope Scope) (*Schema, error)
	// Query runs a read-only statement and streams the result. Cancelling
	// ctx must stop the statement at the source. The returned stream holds
	// a connection until it is closed.
	Query(ctx context.Context, q Query) (ResultStream, error)
	// Close releases all resources. It is safe to call more than once.
	Close() error
}

// Query is a statement to execute.
type Query struct {
	// SQL in the source's dialect, with placeholders for Args in the
	// dialect's parameter style.
	SQL string
	// Args are bound as parameters, never interpolated into SQL.
	Args []any
	// MaxRows stops the stream after this many rows and marks it
	// truncated; zero means no limit beyond the source's Limits.MaxRows.
	MaxRows int64
	// BatchSize is the preferred number of rows per record batch; zero
	// means DefaultBatchSize.
	BatchSize int
	// Bulk marks a deliberate full read by trusted server code (extract
	// refresh): the source's row limit does not cap MaxRows, and Timeout
	// replaces the statement timeout. The concurrency limit still applies,
	// so a bulk read competes with live queries for the same slots.
	Bulk bool
	// Timeout bounds a Bulk query including streaming; zero keeps the
	// statement timeout.
	Timeout time.Duration
}

// DefaultBatchSize is the number of rows per record batch when a query does
// not specify one.
const DefaultBatchSize = 2048

// ResultStream iterates over the record batches of a query result. It is
// not safe for concurrent use. Typical use:
//
//	defer rs.Close()
//	for rs.Next() {
//		rec := rs.RecordBatch() // valid until the next call to Next
//	}
//	if err := rs.Err(); err != nil { ... }
type ResultStream interface {
	// Schema describes the result columns. It is available before the
	// first call to Next.
	Schema() *arrow.Schema
	// Next advances to the next record batch, returning false at the end
	// of the result or on error.
	Next() bool
	// RecordBatch returns the current batch. It is released by the next
	// call to Next or Close; call Retain to keep it longer.
	RecordBatch() arrow.RecordBatch
	// Err returns the error, if any, that ended iteration.
	Err() error
	// Truncated reports whether the row limit cut the result short. It is
	// final once Next has returned false.
	Truncated() bool
	// Close stops the query if it is still running and releases its
	// connection. It is safe to call more than once.
	Close() error
}

// Scope limits introspection. The zero value means everything visible.
type Scope struct {
	// Schemas restricts introspection to these namespaces.
	Schemas []string
	// Tables restricts introspection to these table names (within Schemas
	// if given).
	Tables []string
}

// Includes reports whether a table is within the scope.
func (s Scope) Includes(schema, table string) bool {
	return (len(s.Schemas) == 0 || contains(s.Schemas, schema)) &&
		(len(s.Tables) == 0 || contains(s.Tables, table))
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Schema is the result of introspection.
type Schema struct {
	Tables         []Table
	IntrospectedAt time.Time
}

// TableKind distinguishes tables from views.
type TableKind string

// Table kinds.
const (
	KindTable            TableKind = "table"
	KindView             TableKind = "view"
	KindMaterialisedView TableKind = "materialized_view" //nolint:misspell // SQL term
)

// Table describes a table or view.
type Table struct {
	// Schema is the namespace; empty for engines without schemas.
	Schema      string
	Name        string
	Kind        TableKind
	Comment     string
	Columns     []Column
	PrimaryKey  []string
	ForeignKeys []ForeignKey
	// RowEstimate is the engine's row count estimate, or -1 if unknown.
	RowEstimate int64
}

// Column describes a table column.
type Column struct {
	Name string
	// DatabaseType is the engine's own type name, for display.
	DatabaseType string
	Type         Type
	Nullable     bool
	Comment      string
	// Position is the 1-based ordinal position in the table.
	Position int
}

// ForeignKey describes a foreign key constraint.
type ForeignKey struct {
	Name              string
	Columns           []string
	ReferencedSchema  string
	ReferencedTable   string
	ReferencedColumns []string
}
