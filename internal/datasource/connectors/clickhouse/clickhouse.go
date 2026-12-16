// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package clickhouse connects Kpivia to ClickHouse over its native
// protocol through clickhouse-go.
//
// Every query runs with readonly = 2, which rejects INSERT, ALTER, DDL and
// other writes whatever the user's grants, while still letting Kpivia send
// the settings below. Cancelling a query sends a native cancel packet,
// which stops it on the server. Statement arguments are bound client-side
// with ? placeholders, as the semantic layer's ClickHouse dialect expects.
package clickhouse

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net"
	"strconv"
	"strings"
	"time"

	ch "github.com/ClickHouse/clickhouse-go/v2"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "clickhouse"

// Default native protocol ports.
const (
	PortPlain = 9000
	PortTLS   = 9440
)

// Connector implements datasource.Connector for ClickHouse.
type Connector struct{}

// New returns the ClickHouse connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "ClickHouse",
		Dialect:     "clickhouse",
		DefaultPort: PortTLS,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: true,
			Cancel: true, Schemas: true,
		},
	}
}

// Open implements datasource.Connector.
func (c Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	opts, err := options(cfg, env)
	if err != nil {
		return nil, err
	}
	db := ch.OpenDB(opts)
	l := cfg.Limits.WithDefaults()
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db}, nil
}

// settings are sent with every query. readonly = 2 forbids writes and
// changing readonly itself, but allows the other settings. The rest make
// results match the semantic layer's expectations: SQL NULLs for
// unmatched outer join rows, and lenient string to DateTime casts.
func settings(cfg datasource.Config) ch.Settings {
	l := cfg.Limits.WithDefaults()
	secs := max(int(math.Ceil(l.StatementTimeout.Seconds())), 1)
	return ch.Settings{
		"readonly":                      2,
		"max_execution_time":            max(secs, 1),
		"join_use_nulls":                1,
		"cast_string_to_date_time_mode": "best_effort",
		"timeout_overflow_mode":         "throw",
	}
}

func options(cfg datasource.Config, env datasource.Env) (*ch.Options, error) {
	tlsCfg, err := cfg.TLS.Build(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	port := cfg.Port
	if port == 0 {
		port = PortPlain
		if tlsCfg != nil {
			port = PortTLS
		}
	}
	if port > 65535 {
		return nil, fmt.Errorf("%w: port out of range", datasource.ErrInvalidConfig)
	}
	l := cfg.Limits.WithDefaults()
	database := cfg.Database
	if database == "" {
		database = "default"
	}
	return &ch.Options{
		Protocol: ch.Native,
		Addr:     []string{net.JoinHostPort(cfg.Host, strconv.Itoa(port))},
		Auth:     ch.Auth{Database: database, Username: cfg.Username, Password: cfg.Password},
		// clickhouse-go only applies TLS itself when it dials; with a custom
		// dialer (egress policy, SSH) the handshake happens here.
		DialContext: func(ctx context.Context, addr string) (net.Conn, error) {
			c, err := env.Dialer.DialContext(ctx, "tcp", addr)
			if err != nil || tlsCfg == nil {
				return c, err
			}
			tc := tls.Client(c, tlsCfg)
			if err := tc.HandshakeContext(ctx); err != nil {
				_ = c.Close()
				return nil, err
			}
			return tc, nil
		},
		DialTimeout: l.ConnectTimeout,
		Settings:    settings(cfg),
		ClientInfo:  ch.ClientInfo{Products: []struct{ Name, Version string }{{Name: "kpivia"}}},
		Compression: &ch.Compression{Method: ch.CompressionLZ4},
	}, nil
}

type conn struct{ db *sql.DB }

func (c *conn) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

func (c *conn) Close() error { return c.db.Close() }

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	return sqlexec.Query(ctx, c.db, q, sqlexec.Options{MapType: mapType, Normalise: normalise})
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	t, p, s := columnType(ct.DatabaseTypeName())
	return sqlexec.ColumnType{Type: t, Precision: p, Scale: s}
}

// unwrap strips Nullable(...) and LowCardinality(...) wrappers.
func unwrap(typ string) (inner string, nullable bool) {
	for {
		switch {
		case strings.HasPrefix(typ, "Nullable(") && strings.HasSuffix(typ, ")"):
			typ, nullable = typ[len("Nullable("):len(typ)-1], true
		case strings.HasPrefix(typ, "LowCardinality(") && strings.HasSuffix(typ, ")"):
			typ = typ[len("LowCardinality(") : len(typ)-1]
		default:
			return typ, nullable
		}
	}
}

// columnType maps a ClickHouse type name onto a logical type, with the
// precision and scale of decimals.
func columnType(name string) (datasource.Type, int32, int32) {
	typ, _ := unwrap(strings.TrimSpace(name))
	base, args := typ, ""
	if i := strings.IndexByte(typ, '('); i >= 0 && strings.HasSuffix(typ, ")") {
		base, args = typ[:i], typ[i+1:len(typ)-1]
	}
	switch base {
	case "Bool":
		return datasource.TypeBoolean, 0, 0
	case "Int8", "Int16", "Int32", "Int64", "UInt8", "UInt16", "UInt32":
		return datasource.TypeInteger, 0, 0
	case "UInt64":
		// Up to 2^64-1: a decimal keeps it exact.
		return datasource.TypeDecimal, 20, 0
	case "Int128", "UInt128", "Int256", "UInt256":
		return datasource.TypeDecimal, 77, 0
	case "Float32", "Float64", "BFloat16":
		return datasource.TypeFloat, 0, 0
	case "Decimal", "Decimal32", "Decimal64", "Decimal128", "Decimal256":
		p, s := decimalSize(base, args)
		return datasource.TypeDecimal, p, s
	case "Date", "Date32":
		return datasource.TypeDate, 0, 0
	case "DateTime", "DateTime64":
		return datasource.TypeTimestamp, 0, 0
	case "Time", "Time64":
		return datasource.TypeTime, 0, 0
	case "String", "FixedString", "UUID", "IPv4", "IPv6", "Enum8", "Enum16", "Enum":
		return datasource.TypeString, 0, 0
	case "JSON", "Object", "Array", "Map", "Tuple", "Nested", "Variant", "Dynamic":
		return datasource.TypeJSON, 0, 0
	}
	return datasource.TypeUnknown, 0, 0
}

// decimalSize parses Decimal(P, S), Decimal32(S) and friends.
func decimalSize(base, args string) (int32, int32) {
	parts := strings.Split(args, ",")
	num := func(s string) int32 {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
		if err != nil {
			return 0
		}
		return int32(n)
	}
	switch base {
	case "Decimal32":
		return 9, num(parts[0])
	case "Decimal64":
		return 18, num(parts[0])
	case "Decimal128":
		return 38, num(parts[0])
	case "Decimal256":
		return 76, num(parts[0])
	}
	if len(parts) == 2 {
		return num(parts[0]), num(parts[1])
	}
	if len(parts) == 1 && parts[0] != "" {
		return num(parts[0]), 0
	}
	return 10, 0
}

// normalise turns driver values the converters do not know into ones they
// do: net.IP and UUIDs become text, small unsigned and signed integers
// widen, and nested values stay as they are for JSON rendering.
func normalise(ct *sql.ColumnType, v any) any {
	switch x := v.(type) {
	case []byte:
		// Array(UInt8) arrives as []byte; render it as numbers, not text.
		if ct != nil && strings.HasPrefix(ct.DatabaseTypeName(), "Array(") {
			out := make([]int, len(x))
			for i, b := range x {
				out[i] = int(b)
			}
			return out
		}
	case big.Int:
		return x.String()
	case time.Time, time.Duration:
		return v
	case net.IP:
		return x.String()
	case fmt.Stringer:
		// UUIDs, decimals, big integers: text the converters parse exactly.
		return x.String()
	case float32:
		return float64(x)
	case int32:
		return int64(x)
	case uint32:
		return int64(x)
	}
	return v
}

const tablesSQL = `
SELECT database, name, engine, comment, if(isNull(total_rows), toInt64(-1), toInt64(total_rows))
FROM system.tables
WHERE database NOT IN ('system', 'INFORMATION_SCHEMA', 'information_schema')
  AND NOT is_temporary
ORDER BY database, name`

const columnsSQL = `
SELECT database, table, toInt64(position), name, type, comment, toInt64(is_in_primary_key)
FROM system.columns
WHERE database NOT IN ('system', 'INFORMATION_SCHEMA', 'information_schema')
ORDER BY database, table, position`

type tableKey struct{ schema, name string }

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	var tables []datasource.Table
	index := map[tableKey]int{}
	err := each(ctx, c.db, tablesSQL, func(rows *sql.Rows) error {
		var (
			t      datasource.Table
			engine string
		)
		if err := rows.Scan(&t.Schema, &t.Name, &engine, &t.Comment, &t.RowEstimate); err != nil {
			return err
		}
		if !scope.Includes(t.Schema, t.Name) {
			return nil
		}
		switch engine {
		case "View", "LiveView", "WindowView":
			t.Kind = datasource.KindView
		case "MaterializedView":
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
	err = each(ctx, c.db, columnsSQL, func(rows *sql.Rows) error {
		var (
			k   tableKey
			col datasource.Column
			pk  int64
		)
		if err := rows.Scan(&k.schema, &k.name, &col.Position, &col.Name, &col.DatabaseType, &col.Comment, &pk); err != nil {
			return err
		}
		i, ok := index[k]
		if !ok {
			return nil
		}
		col.Type, _, _ = columnType(col.DatabaseType)
		_, col.Nullable = unwrap(col.DatabaseType)
		tables[i].Columns = append(tables[i].Columns, col)
		if pk != 0 {
			tables[i].PrimaryKey = append(tables[i].PrimaryKey, col.Name)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("columns: %w", err)
	}
	return &datasource.Schema{Tables: tables}, nil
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
