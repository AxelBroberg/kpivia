// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package snowflake connects Kpivia to Snowflake through the SQL API v2
// (REST over HTTPS) with key pair JWT or programmatic access token
// authentication. It does not use the official Go driver, so Kpivia gains
// no cloud SDK dependencies; the REST layer in api.go is a small
// database/sql driver and the connector reuses internal/datasource/sqlexec.
//
// Snowflake offers no read-only session mode. Kpivia rejects statements
// that are not queries, but the real protection is a role that only has
// SELECT and USAGE privileges (see docs/operations/data-sources.md). Each
// query is cancelled at the source when its context ends, and Kpivia's
// statement timeout is sent as the statement's own timeout.
package snowflake

import (
	"context"
	"crypto/rsa"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "snowflake"

// Option keys.
const (
	OptionAccount    = "account"     // account identifier, e.g. myorg-myaccount
	OptionWarehouse  = "warehouse"   // virtual warehouse that runs queries
	OptionRole       = "role"        // role to use
	OptionSchema     = "schema"      // default schema
	OptionPrivateKey = "private_key" // PEM, unencrypted PKCS#8; secret
)

// Connector implements datasource.Connector for Snowflake.
type Connector struct{}

// New returns the Snowflake connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "Snowflake",
		Dialect:     "snowflake",
		DefaultPort: 443,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: false,
			Cancel: true, Schemas: true, ForeignKeys: false,
		},
		Options: []datasource.Option{
			{Key: OptionAccount, Description: "Account identifier, for example myorg-myaccount (required)"},
			{Key: OptionWarehouse, Description: "Virtual warehouse that runs queries (required)"},
			{Key: OptionRole, Description: "Role to use; give it SELECT and USAGE only"},
			{Key: OptionSchema, Description: "Default schema"},
			{Key: OptionPrivateKey, Description: "Unencrypted PKCS#8 RSA private key (PEM) for key pair authentication; leave empty to use a programmatic access token as the password", Secret: true},
		},
	}
}

type keyAuth struct {
	key           *rsa.PrivateKey
	account, user string
}

func (k keyAuth) header(now time.Time) (string, string, error) {
	t, err := signJWT(k.key, k.account, k.user, now)
	return t, "KEYPAIR_JWT", err
}

type tokenAuth struct{ token string }

func (t tokenAuth) header(time.Time) (string, string, error) {
	return t.token, "PROGRAMMATIC_ACCESS_TOKEN", nil
}

// Open implements datasource.Connector.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	account := strings.TrimSpace(cfg.Options[OptionAccount])
	if account == "" {
		return nil, fmt.Errorf("%w: option %q is required", datasource.ErrInvalidConfig, OptionAccount)
	}
	if strings.ContainsAny(account, "/:@?# ") {
		return nil, fmt.Errorf("%w: invalid account identifier", datasource.ErrInvalidConfig)
	}
	if cfg.Username == "" {
		return nil, fmt.Errorf("%w: username is required", datasource.ErrInvalidConfig)
	}
	if cfg.Options[OptionWarehouse] == "" {
		return nil, fmt.Errorf("%w: option %q is required", datasource.ErrInvalidConfig, OptionWarehouse)
	}
	var auth authenticator
	switch {
	case cfg.Options[OptionPrivateKey] != "":
		key, err := parsePrivateKey(cfg.Options[OptionPrivateKey])
		if err != nil {
			return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
		}
		auth = keyAuth{key: key, account: account, user: cfg.Username}
	case cfg.Password != "":
		auth = tokenAuth{token: cfg.Password}
	default:
		return nil, fmt.Errorf("%w: set a private key or a programmatic access token", datasource.ErrInvalidConfig)
	}
	host := cfg.Host
	if host == "" {
		host = strings.ToLower(account) + ".snowflakecomputing.com"
	}
	scheme := "https"
	tlsCfg, err := cfg.TLS.Build(host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	if cfg.TLS.Mode == datasource.TLSDisable {
		scheme = "http" // development and tests only
	}
	port := cfg.Port
	if port == 0 {
		port = 443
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
		Proxy:                 nil, // egress policy applies; never use ambient proxies
	}
	base := scheme + "://" + datasource.Config{Host: host, Port: port}.Address(443)
	ac := apiConfig{
		baseURL: base, auth: auth, http: &http.Client{Transport: tr},
		database: cfg.Database, schema: cfg.Options[OptionSchema],
		warehouse: cfg.Options[OptionWarehouse], role: cfg.Options[OptionRole],
		timeout: l.StatementTimeout,
	}
	db := sql.OpenDB(&apiConnector{cfg: ac})
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, database: cfg.Database, tr: tr}, nil
}

type conn struct {
	db       *sql.DB
	database string
	tr       *http.Transport
	once     sync.Once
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
	case "FIXED":
		p, s, ok := ct.DecimalSize()
		if ok && s == 0 && p <= 18 {
			return sqlexec.ColumnType{Type: datasource.TypeInteger}
		}
		if ok {
			return sqlexec.ColumnType{Type: datasource.TypeDecimal, Precision: int32(min(p, 38)), Scale: int32(min(s, 38))} // #nosec G115 -- clamped
		}
		return sqlexec.ColumnType{Type: datasource.TypeDecimal, Precision: 38, Scale: 0}
	case "REAL":
		return sqlexec.ColumnType{Type: datasource.TypeFloat}
	case "TEXT":
		return sqlexec.ColumnType{Type: datasource.TypeString}
	case "BOOLEAN":
		return sqlexec.ColumnType{Type: datasource.TypeBoolean}
	case "DATE":
		return sqlexec.ColumnType{Type: datasource.TypeDate}
	case "TIME":
		return sqlexec.ColumnType{Type: datasource.TypeTime}
	case "TIMESTAMP_NTZ", "TIMESTAMP_LTZ", "TIMESTAMP_TZ":
		return sqlexec.ColumnType{Type: datasource.TypeTimestamp}
	case "BINARY":
		return sqlexec.ColumnType{Type: datasource.TypeBinary}
	case "VARIANT", "OBJECT", "ARRAY":
		return sqlexec.ColumnType{Type: datasource.TypeJSON}
	}
	return sqlexec.ColumnType{Type: datasource.TypeString}
}

// columnType maps INFORMATION_SCHEMA.COLUMNS.DATA_TYPE onto logical types.
func columnType(dataType string, scale int64) datasource.Type {
	switch strings.ToUpper(dataType) {
	case "NUMBER", "DECIMAL", "NUMERIC":
		if scale == 0 {
			return datasource.TypeInteger
		}
		return datasource.TypeDecimal
	case "INT", "INTEGER", "BIGINT", "SMALLINT", "TINYINT", "BYTEINT":
		return datasource.TypeInteger
	case "FLOAT", "FLOAT4", "FLOAT8", "DOUBLE", "DOUBLE PRECISION", "REAL":
		return datasource.TypeFloat
	case "TEXT", "VARCHAR", "CHAR", "CHARACTER", "STRING":
		return datasource.TypeString
	case "BOOLEAN":
		return datasource.TypeBoolean
	case "DATE":
		return datasource.TypeDate
	case "TIME":
		return datasource.TypeTime
	case "TIMESTAMP_NTZ", "TIMESTAMP_LTZ", "TIMESTAMP_TZ", "TIMESTAMP", "DATETIME":
		return datasource.TypeTimestamp
	case "BINARY", "VARBINARY":
		return datasource.TypeBinary
	case "VARIANT", "OBJECT", "ARRAY":
		return datasource.TypeJSON
	}
	return datasource.TypeUnknown
}

// quoteIdent quotes a Snowflake identifier (double quotes, doubled inside).
func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

type tableKey struct{ schema, name string }

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	if c.database == "" {
		return nil, fmt.Errorf("%w: a database is required to list tables", datasource.ErrInvalidConfig)
	}
	db := quoteIdent(c.database)
	var tables []datasource.Table
	index := map[tableKey]int{}
	err := each(ctx, c.db, `SELECT table_schema, table_name, table_type, COALESCE(comment, ''), COALESCE(row_count, -1)
FROM `+db+`.information_schema.tables WHERE table_schema <> 'INFORMATION_SCHEMA' ORDER BY 1, 2`,
		func(r *sql.Rows) error {
			var t datasource.Table
			var typ string
			if err := r.Scan(&t.Schema, &t.Name, &typ, &t.Comment, &t.RowEstimate); err != nil {
				return err
			}
			if !scope.Includes(t.Schema, t.Name) {
				return nil
			}
			switch typ {
			case "VIEW":
				t.Kind = datasource.KindView
			case "MATERIALIZED VIEW": //nolint:misspell // Snowflake table_type value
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
	err = each(ctx, c.db, `SELECT table_schema, table_name, ordinal_position, column_name, data_type,
       COALESCE(numeric_scale, 0), is_nullable = 'YES', COALESCE(comment, '')
FROM `+db+`.information_schema.columns WHERE table_schema <> 'INFORMATION_SCHEMA' ORDER BY 1, 2, 3`,
		func(r *sql.Rows) error {
			var (
				k     tableKey
				col   datasource.Column
				scale int64
			)
			if err := r.Scan(&k.schema, &k.name, &col.Position, &col.Name, &col.DatabaseType, &scale, &col.Nullable, &col.Comment); err != nil {
				return err
			}
			if i, ok := index[k]; ok {
				col.Type = columnType(col.DatabaseType, scale)
				tables[i].Columns = append(tables[i].Columns, col)
			}
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("columns: %w", err)
	}
	// Primary keys are informational in Snowflake but useful for joins.
	err = each(ctx, c.db, `SHOW PRIMARY KEYS IN DATABASE `+db, func(r *sql.Rows) error {
		cols, err := r.Columns()
		if err != nil {
			return err
		}
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := r.Scan(ptrs...); err != nil {
			return err
		}
		m := map[string]string{}
		for i, name := range cols {
			m[name] = vals[i].String
		}
		i, ok := index[tableKey{m["schema_name"], m["table_name"]}]
		if !ok {
			return nil
		}
		seq, _ := strconv.Atoi(m["key_sequence"])
		pk := tables[i].PrimaryKey
		for len(pk) < seq {
			pk = append(pk, "")
		}
		if seq > 0 {
			pk[seq-1] = m["column_name"]
		}
		tables[i].PrimaryKey = pk
		return nil
	})
	if err != nil {
		// SHOW PRIMARY KEYS needs privileges some roles lack; keep the rest.
		if ctx.Err() != nil {
			return nil, fmt.Errorf("primary keys: %w", err)
		}
		for i := range tables {
			tables[i].PrimaryKey = nil
		}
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
