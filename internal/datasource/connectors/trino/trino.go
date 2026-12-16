// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package trino connects Kpivia to Trino and Starburst through the Trino
// client REST protocol. It uses no driver dependency: api.go is a small
// database/sql driver and the connector reuses internal/datasource/sqlexec.
//
// Trino has no read-only session mode. Kpivia refuses statements that are
// not queries, but the real protection is the catalogs' access control: use
// a user that may only SELECT (and set the connector's own write switches
// off). The connection's statement timeout becomes query_max_run_time, and
// cancelling a query, or closing its result early, deletes the query on the
// coordinator.
package trino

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
const Kind datasource.Kind = "trino"

// Option keys.
const (
	OptionSchema      = "schema"       // default schema for unqualified tables
	OptionAccessToken = "access_token" // bearer token (JWT or OAuth2 access token); secret
)

// Connector implements datasource.Connector for Trino.
type Connector struct{}

// New returns the Trino connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "Trino",
		Dialect:     "trino",
		DefaultPort: 8443,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: false,
			Cancel: true, Schemas: true, ForeignKeys: false,
		},
		Options: []datasource.Option{
			{Key: OptionSchema, Description: "Default schema for unqualified table names"},
			{Key: OptionAccessToken, Description: "Bearer token (JWT or OAuth2) instead of a password", Secret: true},
		},
	}
}

// Open implements datasource.Connector. cfg.Database is the catalog;
// cfg.Username is the Trino user. A password is sent as HTTP basic
// authentication and requires TLS, as Trino itself does.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	if cfg.Host == "" {
		return nil, fmt.Errorf("%w: host is required", datasource.ErrInvalidConfig)
	}
	if cfg.Username == "" {
		return nil, fmt.Errorf("%w: username is required", datasource.ErrInvalidConfig)
	}
	if cfg.Database == "" {
		return nil, fmt.Errorf("%w: database must be the catalog name", datasource.ErrInvalidConfig)
	}
	token := cfg.Options[OptionAccessToken]
	insecure := cfg.TLS.Mode == datasource.TLSDisable
	if insecure && (cfg.Password != "" || token != "") {
		return nil, fmt.Errorf("%w: credentials are only sent over TLS", datasource.ErrInvalidConfig)
	}
	tlsCfg, err := cfg.TLS.Build(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	scheme, defaultPort := "https", 8443
	if insecure {
		scheme, defaultPort = "http", 8080
	}
	if cfg.Port == 0 {
		cfg.Port = defaultPort
	}
	l := cfg.Limits.WithDefaults()
	tr := &http.Transport{
		DialContext:           env.Dialer.DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   l.ConnectTimeout,
		ResponseHeaderTimeout: max(l.StatementTimeout, time.Minute) + time.Minute,
		MaxIdleConnsPerHost:   l.MaxIdleConns,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
		Proxy:                 nil, // the egress policy applies; never use ambient proxies
	}
	ac := apiConfig{
		baseURL: scheme + "://" + cfg.Address(defaultPort),
		http:    &http.Client{Transport: tr, CheckRedirect: noRedirect},
		user:    cfg.Username, password: cfg.Password, token: token,
		catalog: cfg.Database, schema: cfg.Options[OptionSchema], timeout: l.StatementTimeout,
	}
	db := sql.OpenDB(&apiConnector{cfg: ac})
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, catalog: cfg.Database, tr: tr}, nil
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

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
	case "BIGINT", "INTEGER", "SMALLINT", "TINYINT":
		return sqlexec.ColumnType{Type: datasource.TypeInteger}
	case "DOUBLE", "REAL":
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
	case "TIME", "TIME WITH TIME ZONE":
		return sqlexec.ColumnType{Type: datasource.TypeTime}
	case "TIMESTAMP", "TIMESTAMP WITH TIME ZONE":
		return sqlexec.ColumnType{Type: datasource.TypeTimestamp}
	case "VARBINARY":
		return sqlexec.ColumnType{Type: datasource.TypeBinary}
	case "JSON", "ARRAY", "MAP", "ROW":
		return sqlexec.ColumnType{Type: datasource.TypeJSON}
	}
	return sqlexec.ColumnType{Type: datasource.TypeString}
}

// columnType maps information_schema.columns.data_type onto logical types.
func columnType(dataType string) datasource.Type {
	t := baseType(dataType)
	switch t {
	case "bigint", "integer", "smallint", "tinyint":
		return datasource.TypeInteger
	case "double", "real":
		return datasource.TypeFloat
	case "decimal":
		return datasource.TypeDecimal
	case "boolean":
		return datasource.TypeBoolean
	case "varchar", "char", "uuid", "ipaddress":
		return datasource.TypeString
	case "varbinary":
		return datasource.TypeBinary
	case "date":
		return datasource.TypeDate
	case "time", "time with time zone":
		return datasource.TypeTime
	case "timestamp", "timestamp with time zone":
		return datasource.TypeTimestamp
	case "json", "map", "row":
		return datasource.TypeJSON
	}
	if strings.HasPrefix(t, "array") {
		return datasource.TypeJSON
	}
	return datasource.TypeUnknown
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

type tableKey struct{ schema, name string }

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	prefix := quote(c.catalog) + ".information_schema."
	var tables []datasource.Table
	index := map[tableKey]int{}
	err := each(ctx, c.db, `SELECT table_schema, table_name, table_type FROM `+prefix+`tables
WHERE table_schema <> 'information_schema' ORDER BY 1, 2`, func(r *sql.Rows) error {
		var t datasource.Table
		var typ string
		if err := r.Scan(&t.Schema, &t.Name, &typ); err != nil {
			return err
		}
		if !scope.Includes(t.Schema, t.Name) {
			return nil
		}
		t.RowEstimate = -1
		t.Kind = datasource.KindTable
		if strings.EqualFold(typ, "VIEW") {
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
