// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package sqlexec implements datasource.ResultStream for connectors built
// on database/sql. It maps column types onto Kpivia's logical types,
// converts driver values into Arrow record batches and enforces the row
// limit by reading one row past it and then closing the cursor.
package sqlexec

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// ColumnType is the resolved type of a result column.
type ColumnType struct {
	Type      datasource.Type
	Precision int32
	Scale     int32
}

// TypeMapper resolves the logical type of a result column. Connectors may
// supply their own and fall back to MapColumnType.
type TypeMapper func(ct *sql.ColumnType) ColumnType

// Querier is satisfied by *sql.DB, *sql.Conn and *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Options configure Query.
type Options struct {
	// Allocator defaults to memory.DefaultAllocator.
	Allocator memory.Allocator
	// MapType defaults to MapColumnType.
	MapType TypeMapper
	// InferUnknown resolves columns that MapType leaves unknown (for
	// example SQLite expressions, which have no declared type) from the Go
	// type of the first row's values.
	InferUnknown bool
	// Normalise, if set, rewrites driver values before conversion; for
	// example to render driver-specific types as text.
	Normalise func(ct *sql.ColumnType, v any) any
	// OnDone, if set, runs once when iteration ends (all rows read, the row
	// limit reached or an error), before Close. Connectors use it to learn
	// that the statement no longer runs.
	OnDone func()
	// OnClose runs once when the stream is closed, after the rows; use it
	// to release a dedicated connection or roll back a transaction.
	OnClose func() error
}

// Query executes q and returns a stream over its rows.
func Query(ctx context.Context, db Querier, q datasource.Query, opts Options) (datasource.ResultStream, error) {
	rows, err := db.QueryContext(ctx, q.SQL, q.Args...)
	if err != nil {
		if opts.OnClose != nil {
			err = errors.Join(err, opts.OnClose())
		}
		return nil, err
	}
	s, err := NewStream(rows, q, opts)
	if err != nil {
		_ = rows.Close()
		if opts.OnClose != nil {
			err = errors.Join(err, opts.OnClose())
		}
		return nil, err
	}
	return s, nil
}

// NewStream wraps rows that the caller has already obtained. The stream
// takes ownership of rows.
func NewStream(rows *sql.Rows, q datasource.Query, opts Options) (*Stream, error) {
	cts, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	mapType := opts.MapType
	if mapType == nil {
		mapType = MapColumnType
	}
	alloc := opts.Allocator
	if alloc == nil {
		alloc = memory.DefaultAllocator
	}
	fields := make([]arrow.Field, len(cts))
	types := make([]ColumnType, len(cts))
	for i, ct := range cts {
		types[i] = mapType(ct)
		nullable, ok := ct.Nullable()
		if !ok {
			nullable = true
		}
		fields[i] = datasource.Field(ct.Name(), types[i].Type, nullable, types[i].Precision, types[i].Scale)
		// Builders cannot reject a NULL, so declare every field nullable
		// unless the engine guaranteed otherwise.
		fields[i].Nullable = nullable || !ok
	}
	st := &Stream{
		rows:      rows,
		cts:       cts,
		normalise: opts.Normalise,
		types:     types,
		alloc:     alloc,
		maxRows:   q.MaxRows,
		onClose:   opts.OnClose,
		scanDest:  makeScanDest(len(cts)),
	}
	if opts.InferUnknown && hasUnknown(types) {
		if err := st.peek(fields); err != nil {
			return nil, err
		}
	}
	st.schema = arrow.NewSchema(fields, nil)
	batch := q.BatchSize
	if batch <= 0 {
		batch = datasource.DefaultBatchSize
	}
	st.batch = batch
	return st, nil
}

func hasUnknown(types []ColumnType) bool {
	for _, t := range types {
		if t.Type == datasource.TypeUnknown {
			return true
		}
	}
	return false
}

// peek reads the first row and infers unknown column types from it. The
// row is kept and emitted by the first call to Next.
func (s *Stream) peek(fields []arrow.Field) error {
	if !s.rows.Next() {
		return s.rows.Err()
	}
	if err := s.rows.Scan(s.scanDest...); err != nil {
		return err
	}
	s.pending = true
	for i, t := range s.types {
		if t.Type != datasource.TypeUnknown {
			continue
		}
		var inferred datasource.Type
		switch (*(s.scanDest[i].(*any))).(type) {
		case int64, int32, int:
			inferred = datasource.TypeInteger
		case float64, float32:
			inferred = datasource.TypeFloat
		case bool:
			inferred = datasource.TypeBoolean
		case time.Time:
			inferred = datasource.TypeTimestamp
		case []byte:
			inferred = datasource.TypeBinary
		default: // string, nil
			inferred = datasource.TypeString
		}
		s.types[i] = ColumnType{Type: inferred}
		fields[i] = datasource.Field(fields[i].Name, inferred, true, 0, 0)
	}
	return nil
}

func makeScanDest(n int) []any {
	dest := make([]any, n)
	for i := range dest {
		dest[i] = new(any)
	}
	return dest
}

// Stream is a ResultStream over *sql.Rows.
type Stream struct {
	rows     *sql.Rows
	schema   *arrow.Schema
	types    []ColumnType
	alloc    memory.Allocator
	maxRows  int64
	batch    int
	onClose  func() error
	onDone   func()
	scanDest []any

	read      int64
	pending   bool // scanDest holds a peeked row not yet emitted
	cts       []*sql.ColumnType
	normalise func(ct *sql.ColumnType, v any) any
	cur       arrow.RecordBatch
	err       error
	done      bool
	truncated bool
	closed    bool
	closeErr  error
}

// Schema implements datasource.ResultStream.
func (s *Stream) Schema() *arrow.Schema { return s.schema }

// RecordBatch implements datasource.ResultStream.
func (s *Stream) RecordBatch() arrow.RecordBatch { return s.cur }

// Err implements datasource.ResultStream.
func (s *Stream) Err() error { return s.err }

// Truncated implements datasource.ResultStream.
func (s *Stream) Truncated() bool { return s.truncated }

// Next implements datasource.ResultStream.
func (s *Stream) Next() bool {
	if s.cur != nil {
		s.cur.Release()
		s.cur = nil
	}
	if s.done || s.closed {
		return false
	}
	b := array.NewRecordBuilder(s.alloc, s.schema)
	defer b.Release()
	n := 0
	for n < s.batch {
		if s.pending {
			s.pending = false
		} else {
			if !s.rows.Next() {
				s.finish(s.rows.Err())
				break
			}
			if err := s.rows.Scan(s.scanDest...); err != nil {
				s.finish(err)
				break
			}
		}
		if s.maxRows > 0 && s.read >= s.maxRows {
			// One row past the limit exists: stop the query now.
			s.truncated = true
			s.finish(nil)
			break
		}
		for i, d := range s.scanDest {
			v := *(d.(*any))
			if s.normalise != nil && v != nil {
				v = s.normalise(s.cts[i], v)
			}
			if err := appendValue(b.Field(i), s.types[i], v); err != nil {
				s.finish(fmt.Errorf("column %q row %d: %w", s.schema.Field(i).Name, s.read+1, err))
				return false
			}
		}
		s.read++
		n++
	}
	if n == 0 || s.err != nil {
		return false
	}
	s.cur = b.NewRecordBatch()
	return true
}

// finish ends iteration, closing the cursor early so the source stops
// producing rows.
func (s *Stream) finish(err error) {
	s.done = true
	defer func() {
		if s.onDone != nil {
			s.onDone()
			s.onDone = nil
		}
	}()
	if err != nil && s.err == nil {
		s.err = err
	}
	if cerr := s.rows.Close(); cerr != nil && s.err == nil && !s.truncated {
		s.err = cerr
	}
}

// Close implements datasource.ResultStream.
func (s *Stream) Close() error {
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	if s.cur != nil {
		s.cur.Release()
		s.cur = nil
	}
	err := s.rows.Close()
	if s.onClose != nil {
		err = errors.Join(err, s.onClose())
	}
	s.closeErr = err
	return err
}

// MapColumnType maps common SQL type names onto logical types, falling back
// to the driver's scan type.
func MapColumnType(ct *sql.ColumnType) ColumnType {
	name := NormaliseTypeName(ct.DatabaseTypeName())
	if t, ok := typeByName(name); ok {
		if t == datasource.TypeDecimal {
			p, s, ok := ct.DecimalSize()
			if ok {
				return ColumnType{Type: t, Precision: int32(min(p, 1<<20)), Scale: int32(min(s, 1<<20))} // #nosec G115 -- clamped
			}
		}
		return ColumnType{Type: t}
	}
	return ColumnType{Type: typeByScanType(ct)}
}

// NormaliseTypeName upper-cases a type name and drops any length,
// precision or modifier suffix: "varchar(255)" becomes "VARCHAR".
func NormaliseTypeName(name string) string {
	name = strings.ToUpper(strings.TrimSpace(name))
	if i := strings.IndexByte(name, '('); i >= 0 {
		name = strings.TrimSpace(name[:i])
	}
	return name
}

// TypeByName maps a normalised SQL type name onto a logical type.
func TypeByName(name string) (datasource.Type, bool) { return typeByName(name) }

func typeByName(name string) (datasource.Type, bool) {
	if strings.HasPrefix(name, "UNSIGNED ") {
		// MySQL reports "UNSIGNED BIGINT" etc.; 64-bit unsigned values may
		// exceed int64.
		if name == "UNSIGNED BIGINT" {
			return datasource.TypeDecimal, true
		}
		return datasource.TypeInteger, true
	}
	switch name {
	case "BOOL", "BOOLEAN", "BIT":
		return datasource.TypeBoolean, true
	case "INT", "INTEGER", "INT2", "INT4", "INT8", "SMALLINT", "BIGINT", "TINYINT",
		"MEDIUMINT", "SERIAL", "BIGSERIAL", "SMALLSERIAL", "YEAR",
		"INT16", "INT32", "INT64", "INT8_", "HUGEINT":
		return datasource.TypeInteger, true
	case "FLOAT", "FLOAT4", "FLOAT8", "DOUBLE", "DOUBLE PRECISION", "REAL", "FLOAT32", "FLOAT64":
		return datasource.TypeFloat, true
	case "DECIMAL", "NUMERIC", "NUMBER", "MONEY", "SMALLMONEY":
		return datasource.TypeDecimal, true
	case "DATE":
		return datasource.TypeDate, true
	case "TIME", "TIMETZ", "TIME WITHOUT TIME ZONE":
		return datasource.TypeTime, true
	case "TIMESTAMP", "TIMESTAMPTZ", "DATETIME", "DATETIME2", "SMALLDATETIME",
		"DATETIMEOFFSET", "TIMESTAMP WITH TIME ZONE", "TIMESTAMP WITHOUT TIME ZONE", "DATETIME64":
		return datasource.TypeTimestamp, true
	case "CHAR", "VARCHAR", "TEXT", "NCHAR", "NVARCHAR", "NTEXT", "BPCHAR", "CITEXT",
		"UUID", "UNIQUEIDENTIFIER", "ENUM", "SET", "NAME", "TINYTEXT", "MEDIUMTEXT",
		"LONGTEXT", "STRING", "CHARACTER VARYING", "CHARACTER", "XML", "INET", "CIDR":
		return datasource.TypeString, true
	case "BYTEA", "BLOB", "BINARY", "VARBINARY", "IMAGE", "TINYBLOB", "MEDIUMBLOB", "LONGBLOB":
		return datasource.TypeBinary, true
	case "JSON", "JSONB":
		return datasource.TypeJSON, true
	}
	return "", false
}

func typeByScanType(ct *sql.ColumnType) datasource.Type {
	st := ct.ScanType()
	if st == nil {
		return datasource.TypeUnknown
	}
	switch st.String() {
	case "int", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32",
		"sql.NullInt64", "sql.NullInt32", "sql.NullInt16", "sql.NullByte":
		return datasource.TypeInteger
	case "float32", "float64", "sql.NullFloat64":
		return datasource.TypeFloat
	case "bool", "sql.NullBool":
		return datasource.TypeBoolean
	case "time.Time", "sql.NullTime":
		return datasource.TypeTimestamp
	case "string", "sql.NullString":
		return datasource.TypeString
	case "[]uint8", "sql.RawBytes":
		return datasource.TypeBinary
	}
	return datasource.TypeUnknown
}
