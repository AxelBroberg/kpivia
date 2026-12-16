// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package duckdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Open implements datasource.Connector.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	path, err := datasource.ResolveDataFile(env.DataDir, cfg.Database, "DuckDB")
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: database file %q is not a regular file", datasource.ErrInvalidConfig, cfg.Database)
	}
	return OpenFile(path, cfg)
}

// OpenFile opens a DuckDB file that the caller has already confined to the
// data directory, with the same read-only hardening as Open. Other
// connectors that store their data as DuckDB files (uploads) use it.
func OpenFile(path string, cfg datasource.Config) (datasource.Conn, error) {
	dsn, err := buildDSN(path, cfg.Options)
	if err != nil {
		return nil, err
	}
	c, err := duckdb.NewConnector(dsn, nil)
	if err != nil {
		return nil, fmt.Errorf("open duckdb: %w", err)
	}
	db := sql.OpenDB(c)
	l := cfg.Limits.WithDefaults()
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, connector: c}, nil
}

// buildDSN adds the hardening settings to path. lock_configuration is
// applied after the others, so no statement can change them later.
func buildDSN(path string, opts map[string]string) (string, error) {
	mem := DefaultMemoryLimit
	if v := opts[OptionMemoryLimit]; v != "" {
		if !validMemory(v) {
			return "", fmt.Errorf("%w: %s must look like 512MB or 2GB", datasource.ErrInvalidConfig, OptionMemoryLimit)
		}
		mem = v
	}
	threads := DefaultThreads
	if v := opts[OptionThreads]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 256 {
			return "", fmt.Errorf("%w: %s must be between 1 and 256", datasource.ErrInvalidConfig, OptionThreads)
		}
		threads = n
	}
	q := url.Values{}
	q.Set("access_mode", "READ_ONLY")
	q.Set("enable_external_access", "false")
	q.Set("autoinstall_known_extensions", "false")
	q.Set("autoload_known_extensions", "false")
	q.Set("allow_community_extensions", "false")
	q.Set("allow_unsigned_extensions", "false")
	q.Set("memory_limit", mem)
	q.Set("threads", strconv.Itoa(threads))
	q.Set("lock_configuration", "true")
	return path + "?" + q.Encode(), nil
}

// validMemory accepts a number followed by a byte unit, nothing else.
func validMemory(v string) bool {
	v = strings.ToUpper(strings.TrimSpace(v))
	for _, unit := range []string{"KIB", "MIB", "GIB", "TIB", "KB", "MB", "GB", "TB"} {
		if num, ok := strings.CutSuffix(v, unit); ok {
			n, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
			return err == nil && n > 0
		}
	}
	return false
}

type conn struct {
	db        *sql.DB
	connector *duckdb.Connector
}

func (c *conn) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

func (c *conn) Close() error { return errors.Join(c.db.Close(), c.connector.Close()) }

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	return sqlexec.Query(ctx, c.db, q, sqlexec.Options{MapType: mapType, Normalise: normalise})
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	t, p, s := columnType(ct.DatabaseTypeName())
	return sqlexec.ColumnType{Type: t, Precision: p, Scale: s}
}

// columnType maps a DuckDB type name onto a logical type, with the
// precision and scale of decimals.
func columnType(name string) (datasource.Type, int32, int32) {
	name = strings.ToUpper(strings.TrimSpace(name))
	switch {
	case strings.HasSuffix(name, "]"), strings.HasPrefix(name, "STRUCT"), strings.HasPrefix(name, "MAP"),
		strings.HasPrefix(name, "UNION"), name == "JSON", name == "VARIANT":
		return datasource.TypeJSON, 0, 0
	case strings.HasPrefix(name, "DECIMAL"):
		var p, s int32 = 18, 3 // DuckDB's default DECIMAL
		if args, ok := strings.CutPrefix(name, "DECIMAL("); ok {
			ps := strings.Split(strings.TrimSuffix(args, ")"), ",")
			if len(ps) == 2 {
				p, s = smallInt(ps[0]), smallInt(ps[1])
			}
		}
		return datasource.TypeDecimal, p, s
	}
	switch name {
	case "BOOLEAN":
		return datasource.TypeBoolean, 0, 0
	case "TINYINT", "SMALLINT", "INTEGER", "BIGINT", "UTINYINT", "USMALLINT", "UINTEGER":
		return datasource.TypeInteger, 0, 0
	case "UBIGINT":
		return datasource.TypeDecimal, 20, 0
	case "HUGEINT", "UHUGEINT":
		return datasource.TypeDecimal, 39, 0
	case "BIGNUM":
		return datasource.TypeString, 0, 0
	case "FLOAT", "DOUBLE":
		return datasource.TypeFloat, 0, 0
	case "DATE":
		return datasource.TypeDate, 0, 0
	case "TIME", "TIMETZ":
		return datasource.TypeTime, 0, 0
	case "TIMESTAMP", "TIMESTAMP_S", "TIMESTAMP_MS", "TIMESTAMP_NS", "TIMESTAMPTZ":
		return datasource.TypeTimestamp, 0, 0
	case "VARCHAR", "UUID", "ENUM", "INTERVAL", "BIT":
		return datasource.TypeString, 0, 0
	case "BLOB":
		return datasource.TypeBinary, 0, 0
	}
	return datasource.TypeUnknown, 0, 0
}

// smallInt parses a decimal precision or scale (DuckDB allows up to 38).
func smallInt(v string) int32 {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 16)
	if err != nil || n < 0 {
		return 0
	}
	return int32(n)
}

// normalise turns DuckDB driver values into ones the converters know.
func normalise(ct *sql.ColumnType, v any) any {
	switch x := v.(type) {
	case []byte:
		if len(x) == 16 && ct != nil && strings.EqualFold(ct.DatabaseTypeName(), "UUID") {
			return formatUUID(x)
		}
	case duckdb.Interval:
		return formatInterval(x)
	case duckdb.Decimal:
		return x.String()
	case duckdb.OrderedMap:
		m := make(map[string]any, x.Len())
		for i, k := range x.Keys() {
			m[fmt.Sprint(k)] = x.Values()[i]
		}
		return m
	case duckdb.Map:
		// JSON objects need string keys.
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[fmt.Sprint(k)] = val
		}
		return m
	case duckdb.Union:
		return x.Value
	case time.Time, string, bool, int64, float64:
		return v
	case float32:
		return float64(x)
	case int32:
		return int64(x)
	case uint32:
		return int64(x)
	case driver.Valuer:
		if dv, err := x.Value(); err == nil {
			return dv
		}
	}
	return v
}

func formatUUID(b []byte) string {
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// formatInterval renders an ISO 8601 duration such as P1M2DT3.5S.
func formatInterval(i duckdb.Interval) string {
	var b strings.Builder
	b.WriteByte('P')
	if i.Months != 0 {
		fmt.Fprintf(&b, "%dM", i.Months)
	}
	if i.Days != 0 {
		fmt.Fprintf(&b, "%dD", i.Days)
	}
	if i.Micros != 0 || (i.Months == 0 && i.Days == 0) {
		secs := strconv.FormatFloat(float64(i.Micros)/1e6, 'f', -1, 64)
		fmt.Fprintf(&b, "T%sS", secs)
	}
	return b.String()
}

const tablesSQL = `
SELECT schema_name, table_name, 'table', coalesce(comment, ''), coalesce(estimated_size, -1)
FROM duckdb_tables() WHERE NOT internal AND NOT temporary
UNION ALL
SELECT schema_name, view_name, 'view', coalesce(comment, ''), -1
FROM duckdb_views() WHERE NOT internal AND NOT temporary
ORDER BY 1, 2`

const columnsSQL = `
SELECT schema_name, table_name, column_index, column_name, data_type, is_nullable, coalesce(comment, '')
FROM duckdb_columns() WHERE NOT internal
ORDER BY 1, 2, 3`

const constraintsSQL = `
SELECT schema_name, table_name, constraint_type, constraint_index,
       constraint_column_names, coalesce(referenced_table, ''), coalesce(referenced_column_names, [])
FROM duckdb_constraints()
WHERE constraint_type IN ('PRIMARY KEY', 'FOREIGN KEY')
ORDER BY 1, 2, 4`

type tableKey struct{ schema, name string }

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	var tables []datasource.Table
	index := map[tableKey]int{}
	err := each(ctx, c.db, tablesSQL, func(rows *sql.Rows) error {
		var (
			t    datasource.Table
			kind string
		)
		if err := rows.Scan(&t.Schema, &t.Name, &kind, &t.Comment, &t.RowEstimate); err != nil {
			return err
		}
		if !scope.Includes(t.Schema, t.Name) {
			return nil
		}
		t.Kind = datasource.KindTable
		if kind == "view" {
			t.Kind = datasource.KindView
		}
		index[tableKey{t.Schema, t.Name}] = len(tables)
		tables = append(tables, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tables: %w", err)
	}
	err = each(ctx, c.db, columnsSQL, func(rows *sql.Rows) error {
		var (
			k   tableKey
			col datasource.Column
		)
		if err := rows.Scan(&k.schema, &k.name, &col.Position, &col.Name, &col.DatabaseType, &col.Nullable, &col.Comment); err != nil {
			return err
		}
		if i, ok := index[k]; ok {
			col.Type, _, _ = columnType(col.DatabaseType)
			tables[i].Columns = append(tables[i].Columns, col)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("columns: %w", err)
	}
	err = each(ctx, c.db, constraintsSQL, func(rows *sql.Rows) error {
		var (
			k                tableKey
			typ, refTable    string
			idx              int64
			cols, refColumns []any
		)
		if err := rows.Scan(&k.schema, &k.name, &typ, &idx, &cols, &refTable, &refColumns); err != nil {
			return err
		}
		i, ok := index[k]
		if !ok {
			return nil
		}
		t := &tables[i]
		if typ == "PRIMARY KEY" {
			t.PrimaryKey = strs(cols)
			return nil
		}
		t.ForeignKeys = append(t.ForeignKeys, datasource.ForeignKey{
			Name: fmt.Sprintf("%s_fk_%d", k.name, idx), Columns: strs(cols),
			ReferencedSchema: k.schema, ReferencedTable: refTable, ReferencedColumns: strs(refColumns),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("constraints: %w", err)
	}
	return &datasource.Schema{Tables: tables}, nil
}

func strs(v []any) []string {
	out := make([]string, 0, len(v))
	for _, x := range v {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func each(ctx context.Context, db *sql.DB, query string, fn func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	for rows.Next() {
		if err := fn(rows); err != nil {
			_ = rows.Close()
			return err
		}
	}
	return errors.Join(rows.Err(), rows.Close())
}

// QueryDB runs q on an open DuckDB database (for example an extract
// generation) and returns the rows with the same type mapping as a DuckDB
// data source. onClose runs when the stream is closed.
func QueryDB(ctx context.Context, db *sql.DB, q datasource.Query, onClose func() error) (datasource.ResultStream, error) {
	return sqlexec.Query(ctx, db, q, sqlexec.Options{MapType: mapType, Normalise: normalise, OnClose: onClose})
}
