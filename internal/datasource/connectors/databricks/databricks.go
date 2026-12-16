// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package databricks connects Kpivia to Databricks SQL warehouses through
// the SQL Statement Execution API with a personal access token or OAuth
// access token. It does not use the official driver, so Kpivia gains no
// dependencies; api.go is a small database/sql driver and the connector
// reuses internal/datasource/sqlexec.
//
// Databricks has no read-only session mode. Kpivia refuses statements that
// are not queries, but the real protection is Unity Catalog: give the
// principal CAN USE on the warehouse and only USE CATALOG, USE SCHEMA and
// SELECT on the data. Results come back inline (JSON), which Databricks
// limits to 25 MiB per statement, so large extracts need a LIMIT or
// aggregation. Cancelling a query cancels the statement at the source.
package databricks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "databricks"

// Option keys.
const (
	OptionWarehouseID = "warehouse_id" // SQL warehouse that runs queries (required)
	OptionSchema      = "schema"       // default schema for unqualified tables
)

// Connector implements datasource.Connector for Databricks.
type Connector struct{}

// New returns the Databricks connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "Databricks",
		Dialect:     "databricks",
		DefaultPort: 443,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: false,
			Cancel: true, Schemas: true, ForeignKeys: false,
		},
		Options: []datasource.Option{
			{Key: OptionWarehouseID, Description: "ID of the SQL warehouse that runs queries (required)"},
			{Key: OptionSchema, Description: "Default schema for unqualified table names"},
		},
	}
}

// Open implements datasource.Connector. cfg.Host is the workspace host name
// (for example adb-1234567890123456.7.azuredatabricks.net), cfg.Database the
// Unity Catalog catalog and cfg.Password a personal access token or OAuth
// access token (for a service principal).
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	if cfg.Host == "" {
		return nil, fmt.Errorf("%w: host must be the workspace host name", datasource.ErrInvalidConfig)
	}
	if cfg.Password == "" {
		return nil, fmt.Errorf("%w: password must be an access token", datasource.ErrInvalidConfig)
	}
	wh := strings.TrimSpace(cfg.Options[OptionWarehouseID])
	if wh == "" || strings.ContainsAny(wh, "/?#% ") {
		return nil, fmt.Errorf("%w: option %q is required", datasource.ErrInvalidConfig, OptionWarehouseID)
	}
	tlsCfg, err := cfg.TLS.Build(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	scheme := "https"
	if cfg.TLS.Mode == datasource.TLSDisable {
		scheme = "http" // development and tests only
	}
	l := cfg.Limits.WithDefaults()
	tr := &http.Transport{
		DialContext:           env.Dialer.DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   l.ConnectTimeout,
		ResponseHeaderTimeout: time.Minute,
		MaxIdleConnsPerHost:   l.MaxIdleConns,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
		Proxy:                 nil, // the egress policy applies; never use ambient proxies
	}
	ac := apiConfig{
		baseURL: scheme + "://" + cfg.Address(443),
		http:    &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		token:   cfg.Password, warehouse: wh, catalog: cfg.Database, schema: cfg.Options[OptionSchema],
	}
	db := sql.OpenDB(&apiConnector{cfg: ac})
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, catalog: cfg.Database, tr: tr}, nil
}

type conn struct {
	db      *sql.DB
	catalog string
	tr      *http.Transport
	once    sync.Once
}

func (c *conn) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

func (c *conn) Close() error {
	var err error
	c.once.Do(func() {
		err = c.db.Close()
		c.tr.CloseIdleConnections()
	})
	return err
}

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	return sqlexec.Query(ctx, c.db, q, sqlexec.Options{MapType: mapType})
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	switch ct.DatabaseTypeName() {
	case "BYTE", "SHORT", "INT", "LONG":
		return sqlexec.ColumnType{Type: datasource.TypeInteger}
	case "FLOAT", "DOUBLE":
		return sqlexec.ColumnType{Type: datasource.TypeFloat}
	case "DECIMAL":
		p, s, ok := ct.DecimalSize()
		if !ok {
			p, s = 38, 0
		}
		return sqlexec.ColumnType{Type: datasource.TypeDecimal, Precision: int32(min(p, 38)), Scale: int32(min(s, 38))} // #nosec G115 -- clamped
	case "BOOLEAN":
		return sqlexec.ColumnType{Type: datasource.TypeBoolean}
	case "DATE":
		return sqlexec.ColumnType{Type: datasource.TypeDate}
	case "TIMESTAMP", "TIMESTAMP_NTZ":
		return sqlexec.ColumnType{Type: datasource.TypeTimestamp}
	case "BINARY":
		return sqlexec.ColumnType{Type: datasource.TypeBinary}
	case "ARRAY", "MAP", "STRUCT", "VARIANT":
		return sqlexec.ColumnType{Type: datasource.TypeJSON}
	}
	return sqlexec.ColumnType{Type: datasource.TypeString} // STRING, CHAR, INTERVAL, ...
}

// columnType maps information_schema.columns.data_type onto logical types.
func columnType(dataType string) datasource.Type {
	t := strings.ToUpper(strings.TrimSpace(dataType))
	if i := strings.IndexAny(t, "(<"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	switch t {
	case "TINYINT", "SMALLINT", "INT", "INTEGER", "BIGINT", "BYTE", "SHORT", "LONG":
		return datasource.TypeInteger
	case "FLOAT", "DOUBLE", "REAL":
		return datasource.TypeFloat
	case "DECIMAL", "DEC", "NUMERIC":
		return datasource.TypeDecimal
	case "BOOLEAN":
		return datasource.TypeBoolean
	case "STRING", "VARCHAR", "CHAR":
		return datasource.TypeString
	case "BINARY":
		return datasource.TypeBinary
	case "DATE":
		return datasource.TypeDate
	case "TIMESTAMP", "TIMESTAMP_NTZ", "TIMESTAMP_LTZ":
		return datasource.TypeTimestamp
	case "ARRAY", "MAP", "STRUCT", "VARIANT":
		return datasource.TypeJSON
	}
	return datasource.TypeUnknown
}

func quote(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

type tableKey struct{ schema, name string }

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	if c.catalog == "" {
		return nil, fmt.Errorf("%w: a catalog (database) is required to list tables", datasource.ErrInvalidConfig)
	}
	prefix := quote(c.catalog) + ".information_schema."
	var tables []datasource.Table
	index := map[tableKey]int{}
	err := each(ctx, c.db, `SELECT table_schema, table_name, table_type, coalesce(comment, '')
FROM `+prefix+`tables WHERE table_schema <> 'information_schema' ORDER BY 1, 2`, func(r *sql.Rows) error {
		var t datasource.Table
		var typ string
		if err := r.Scan(&t.Schema, &t.Name, &typ, &t.Comment); err != nil {
			return err
		}
		if !scope.Includes(t.Schema, t.Name) {
			return nil
		}
		t.RowEstimate = -1
		t.Kind = datasource.KindTable
		switch {
		case strings.Contains(typ, "MATERIALIZED"): //nolint:misspell // Databricks table_type value
			t.Kind = datasource.KindMaterialisedView
		case strings.Contains(typ, "VIEW"):
			t.Kind = datasource.KindView
		}
		index[tableKey{t.Schema, t.Name}] = len(tables)
		tables = append(tables, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tables: %w", err)
	}
	err = each(ctx, c.db, `SELECT table_schema, table_name, ordinal_position, column_name, data_type,
       is_nullable = 'YES', coalesce(comment, '')
FROM `+prefix+`columns WHERE table_schema <> 'information_schema' ORDER BY 1, 2, 3`, func(r *sql.Rows) error {
		var (
			k   tableKey
			col datasource.Column
		)
		if err := r.Scan(&k.schema, &k.name, &col.Position, &col.Name, &col.DatabaseType, &col.Nullable, &col.Comment); err != nil {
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
