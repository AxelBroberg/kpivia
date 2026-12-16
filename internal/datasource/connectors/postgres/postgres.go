// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package postgres connects Kpivia to PostgreSQL and compatible engines
// (Supabase, Neon, TimescaleDB,
// CockroachDB) through pgx.
//
// Every query runs in its own READ ONLY transaction that is rolled back
// afterwards, and sessions default to default_transaction_read_only, so
// even credentials with write privileges cannot change data through
// Kpivia. Cancelling a query sends a PostgreSQL cancel request, which stops
// it on the server.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "postgres"

// Option keys.
const (
	OptionApplicationName = "application_name"
	OptionSearchPath      = "search_path"
)

// Connector implements datasource.Connector for PostgreSQL.
type Connector struct{ v *Variant }

// New returns the PostgreSQL connector.
func New() Connector { return Connector{} }

// Variant adapts the connector to an engine that speaks the PostgreSQL wire
// protocol but differs in its session settings or system catalogues (Amazon
// Redshift). Other connectors build on it with NewVariant.
type Variant struct {
	// Info replaces the connector description.
	Info datasource.Info
	// OmitRuntimeParams lists startup parameters the engine rejects. The
	// read-only transaction per query still applies.
	OmitRuntimeParams []string
	// Introspect replaces the catalogue queries. It runs on the pool and
	// must only issue read-only statements.
	Introspect func(ctx context.Context, db *sql.DB, scope datasource.Scope) (*datasource.Schema, error)
	// MapType replaces the result column type mapping when set.
	MapType func(*sql.ColumnType) sqlexec.ColumnType
}

// NewVariant returns a connector for a PostgreSQL-protocol engine.
func NewVariant(v Variant) Connector { return Connector{v: &v} }

// Info implements datasource.Connector.
func (c Connector) Info() datasource.Info {
	if c.v != nil {
		return c.v.Info
	}
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "PostgreSQL",
		Dialect:     "postgres",
		DefaultPort: 5432,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: true,
			Cancel: true, Schemas: true, ForeignKeys: true,
		},
		Options: []datasource.Option{
			{Key: OptionApplicationName, Description: "application_name reported to the server (default kpivia)"},
			{Key: OptionSearchPath, Description: "search_path for unqualified table names"},
		},
	}
}

// Open implements datasource.Connector.
func (c Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	cc, err := connConfig(cfg, env)
	if err != nil {
		return nil, err
	}
	if c.v != nil {
		for _, k := range c.v.OmitRuntimeParams {
			delete(cc.RuntimeParams, k)
		}
		if cfg.Port == 0 {
			cc.Port = uint16(c.v.Info.DefaultPort) // #nosec G115 -- small constant
		}
	}
	db := stdlib.OpenDB(*cc)
	l := cfg.Limits.WithDefaults()
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, v: c.v}, nil
}

// connConfig builds the pgx configuration from cfg alone. It starts from a
// parsed empty DSN and then overwrites every connection field, so PG*
// environment variables and ~/.pgpass of the server process never leak into
// a data source.
func connConfig(cfg datasource.Config, env datasource.Env) (*pgx.ConnConfig, error) {
	cc, err := pgx.ParseConfig("")
	if err != nil {
		return nil, err
	}
	l := cfg.Limits.WithDefaults()
	port := cfg.Port
	if port == 0 {
		port = 5432
	}
	if port > 65535 {
		return nil, fmt.Errorf("%w: port out of range", datasource.ErrInvalidConfig)
	}
	cc.Host = cfg.Host
	cc.Port = uint16(port) // #nosec G115 -- range checked above
	cc.Database = cfg.Database
	cc.User = cfg.Username
	cc.Password = cfg.Password
	cc.Fallbacks = nil
	cc.ConnectTimeout = l.ConnectTimeout
	cc.TLSConfig, err = cfg.TLS.Build(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	// Resolution happens in the dialer (egress policy) or at the SSH
	// bastion, never here.
	cc.LookupFunc = func(_ context.Context, host string) ([]string, error) { return []string{host}, nil }
	cc.DialFunc = env.Dialer.DialContext
	appName := cfg.Options[OptionApplicationName]
	if appName == "" {
		appName = "kpivia"
	}
	cc.RuntimeParams = map[string]string{
		"application_name":              appName,
		"default_transaction_read_only": "on",
		"statement_timeout":             strconv.FormatInt(l.StatementTimeout.Milliseconds(), 10),
		"idle_in_transaction_session_timeout": strconv.FormatInt(
			max(l.StatementTimeout, time.Minute).Milliseconds(), 10),
	}
	if sp := cfg.Options[OptionSearchPath]; sp != "" {
		cc.RuntimeParams["search_path"] = sp
	}
	return cc, nil
}

type conn struct {
	db *sql.DB
	v  *Variant
}

func (c *conn) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

func (c *conn) Close() error { return c.db.Close() }

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	mt := mapType
	if c.v != nil && c.v.MapType != nil {
		mt = c.v.MapType
	}
	return sqlexec.QueryInTx(ctx, c.db, q, true, sqlexec.Options{MapType: mt})
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	switch ct.DatabaseTypeName() {
	case "TIME", "TIMETZ":
		return sqlexec.ColumnType{Type: datasource.TypeTime}
	case "INTERVAL":
		return sqlexec.ColumnType{Type: datasource.TypeString}
	case "OID":
		return sqlexec.ColumnType{Type: datasource.TypeInteger}
	}
	return sqlexec.MapColumnType(ct)
}

// columnType maps format_type() output onto logical types.
func columnType(formatted string) datasource.Type {
	if strings.HasSuffix(formatted, "[]") {
		return datasource.TypeUnknown
	}
	name := sqlexec.NormaliseTypeName(formatted)
	switch {
	case strings.HasPrefix(name, "TIMESTAMP"):
		return datasource.TypeTimestamp
	case strings.HasPrefix(name, "TIME"):
		return datasource.TypeTime
	case name == "INTERVAL":
		return datasource.TypeString
	}
	if t, ok := sqlexec.TypeByName(name); ok {
		return t
	}
	return datasource.TypeUnknown
}

const tablesSQL = `
SELECT n.nspname, c.relname, c.relkind, coalesce(obj_description(c.oid, 'pg_class'), ''),
       CASE WHEN c.reltuples < 0 THEN -1 ELSE c.reltuples::bigint END
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f')
  AND n.nspname NOT IN ('pg_catalog', 'information_schema')
  AND n.nspname NOT LIKE 'pg\_toast%' AND n.nspname NOT LIKE 'pg\_temp%'
  AND NOT c.relispartition
  AND has_table_privilege(c.oid, 'SELECT')
ORDER BY 1, 2`

const columnsSQL = `
SELECT n.nspname, c.relname, a.attnum, a.attname, format_type(a.atttypid, a.atttypmod),
       NOT a.attnotnull, coalesce(col_description(c.oid, a.attnum), '')
FROM pg_attribute a
JOIN pg_class c ON c.oid = a.attrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE a.attnum > 0 AND NOT a.attisdropped
  AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
  AND n.nspname NOT IN ('pg_catalog', 'information_schema')
  AND n.nspname NOT LIKE 'pg\_toast%' AND n.nspname NOT LIKE 'pg\_temp%'
ORDER BY 1, 2, 3`

const constraintsSQL = `
SELECT n.nspname, c.relname, con.conname, con.contype,
       coalesce(rn.nspname, ''), coalesce(rc.relname, ''),
       k.ord, a.attname, coalesce(ra.attname, '')
FROM pg_constraint con
JOIN pg_class c ON c.oid = con.conrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
CROSS JOIN LATERAL unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord)
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = k.attnum
LEFT JOIN pg_class rc ON rc.oid = con.confrelid
LEFT JOIN pg_namespace rn ON rn.oid = rc.relnamespace
LEFT JOIN pg_attribute ra ON ra.attrelid = con.confrelid AND ra.attnum = con.confkey[k.ord]
WHERE con.contype IN ('p', 'f')
  AND n.nspname NOT IN ('pg_catalog', 'information_schema')
ORDER BY 1, 2, 3, 7`

type tableKey struct{ schema, name string }

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	if c.v != nil && c.v.Introspect != nil {
		return c.v.Introspect(ctx, c.db, scope)
	}
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var tables []datasource.Table
	index := map[tableKey]int{}
	err = each(ctx, tx, tablesSQL, func(rows *sql.Rows) error {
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
		switch kind {
		case "v":
			t.Kind = datasource.KindView
		case "m":
			t.Kind = datasource.KindMaterialisedView
		default:
			t.Kind = datasource.KindTable
		}
		index[tableKey{t.Schema, t.Name}] = len(tables)
		tables = append(tables, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tables: %w", err)
	}
	err = each(ctx, tx, columnsSQL, func(rows *sql.Rows) error {
		var (
			k   tableKey
			col datasource.Column
		)
		if err := rows.Scan(&k.schema, &k.name, &col.Position, &col.Name, &col.DatabaseType, &col.Nullable, &col.Comment); err != nil {
			return err
		}
		if i, ok := index[k]; ok {
			col.Type = columnType(col.DatabaseType)
			tables[i].Columns = append(tables[i].Columns, col)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("columns: %w", err)
	}
	fks := map[string]int{} // schema.table.conname -> index in ForeignKeys
	err = each(ctx, tx, constraintsSQL, func(rows *sql.Rows) error {
		var (
			k                 tableKey
			name, typ, rs, rt string
			ord               int
			col, refCol       string
		)
		if err := rows.Scan(&k.schema, &k.name, &name, &typ, &rs, &rt, &ord, &col, &refCol); err != nil {
			return err
		}
		i, ok := index[k]
		if !ok {
			return nil
		}
		t := &tables[i]
		if typ == "p" {
			t.PrimaryKey = append(t.PrimaryKey, col)
			return nil
		}
		key := k.schema + "\x00" + k.name + "\x00" + name
		j, ok := fks[key]
		if !ok {
			j = len(t.ForeignKeys)
			fks[key] = j
			t.ForeignKeys = append(t.ForeignKeys, datasource.ForeignKey{Name: name, ReferencedSchema: rs, ReferencedTable: rt})
		}
		fk := &t.ForeignKeys[j]
		fk.Columns = append(fk.Columns, col)
		fk.ReferencedColumns = append(fk.ReferencedColumns, refCol)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("constraints: %w", err)
	}
	return &datasource.Schema{Tables: tables}, nil
}

func each(ctx context.Context, tx *sql.Tx, query string, fn func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query)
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
