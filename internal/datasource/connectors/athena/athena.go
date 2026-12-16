// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package athena connects Kpivia to Amazon Athena through its HTTP API with
// AWS access keys (Signature Version 4). It does not use the AWS SDK, so
// Kpivia gains no dependencies; api.go is a small database/sql driver and the
// connector reuses internal/datasource/sqlexec.
//
// Athena has no read-only session mode. Kpivia refuses statements that are
// not queries, but the real protection is IAM: give the principal
// athena:StartQueryExecution, GetQueryExecution, GetQueryResults and
// StopQueryExecution plus read access to the data and the Glue catalog, and
// no write access to anything except the query result location. Set a
// BytesScannedCutoffPerQuery on the workgroup to bound cost. Athena engine
// version 3 is Trino, so the connector uses the "trino" semantic dialect.
// Role assumption (STS) is not supported: pass the temporary credentials and
// session token directly.
package athena

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "athena"

// Option keys.
const (
	OptionRegion       = "region"          // AWS region, for example eu-north-1 (required)
	OptionCatalog      = "catalog"         // data catalog, default AwsDataCatalog
	OptionWorkgroup    = "workgroup"       // Athena workgroup, default primary
	OptionOutput       = "output_location" // s3:// location for results when the workgroup has none
	OptionSessionToken = "session_token"   // temporary credentials only
)

var regionRE = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]+$`)

// Connector implements datasource.Connector for Amazon Athena.
type Connector struct{}

// New returns the Athena connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "Amazon Athena",
		Dialect:     "trino",
		DefaultPort: 443,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: false,
			Cancel: true, Schemas: true, ForeignKeys: false,
		},
		Options: []datasource.Option{
			{Key: OptionRegion, Description: "AWS region, for example eu-north-1 (required)"},
			{Key: OptionCatalog, Description: "Data catalog (default AwsDataCatalog)"},
			{Key: OptionWorkgroup, Description: "Athena workgroup (default primary)"},
			{Key: OptionOutput, Description: "s3:// location for query results when the workgroup defines none"},
			{Key: OptionSessionToken, Description: "Session token for temporary credentials", Secret: true},
		},
	}
}

// Open implements datasource.Connector. cfg.Username is the access key ID,
// cfg.Password the secret access key and cfg.Database the Athena database
// (Glue database) used for unqualified table names. cfg.Host overrides the
// regional endpoint (for tests and VPC endpoints).
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	region := strings.TrimSpace(cfg.Options[OptionRegion])
	if !regionRE.MatchString(region) {
		return nil, fmt.Errorf("%w: option %q must be an AWS region such as eu-north-1", datasource.ErrInvalidConfig, OptionRegion)
	}
	if cfg.Username == "" || cfg.Password == "" {
		return nil, fmt.Errorf("%w: username (access key ID) and password (secret access key) are required", datasource.ErrInvalidConfig)
	}
	if out := cfg.Options[OptionOutput]; out != "" && !strings.HasPrefix(out, "s3://") {
		return nil, fmt.Errorf("%w: option %q must start with s3://", datasource.ErrInvalidConfig, OptionOutput)
	}
	host := cfg.Host
	if host == "" {
		host = "athena." + region + ".amazonaws.com"
	}
	scheme, address := "https", cfg.Address(443)
	if cfg.Host == "" {
		address = host + ":443"
	}
	tlsCfg, err := cfg.TLS.Build(host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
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
		baseURL: scheme + "://" + address,
		http:    &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		region:  region, accessKey: cfg.Username, secretKey: cfg.Password,
		sessionToken: cfg.Options[OptionSessionToken],
		catalog:      cfg.Options[OptionCatalog], database: cfg.Database,
		workgroup: cfg.Options[OptionWorkgroup], output: cfg.Options[OptionOutput],
	}
	db := sql.OpenDB(&apiConnector{cfg: ac})
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, tr: tr}, nil
}

type conn struct {
	db   *sql.DB
	tr   *http.Transport
	once sync.Once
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
	switch strings.ToUpper(ct.DatabaseTypeName()) {
	case "TINYINT", "SMALLINT", "INTEGER", "BIGINT":
		return sqlexec.ColumnType{Type: datasource.TypeInteger}
	case "FLOAT", "REAL", "DOUBLE":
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
	case "TIMESTAMP", "TIMESTAMP WITH TIME ZONE":
		return sqlexec.ColumnType{Type: datasource.TypeTimestamp}
	case "VARBINARY":
		return sqlexec.ColumnType{Type: datasource.TypeBinary}
	case "ARRAY", "MAP", "ROW", "JSON":
		return sqlexec.ColumnType{Type: datasource.TypeString} // returned as text by Athena
	}
	return sqlexec.ColumnType{Type: datasource.TypeString}
}

// columnType maps information_schema.columns.data_type onto logical types.
func columnType(dataType string) datasource.Type {
	t := strings.ToLower(strings.TrimSpace(dataType))
	if i := strings.IndexAny(t, "(<"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	switch t {
	case "tinyint", "smallint", "int", "integer", "bigint":
		return datasource.TypeInteger
	case "float", "real", "double":
		return datasource.TypeFloat
	case "decimal":
		return datasource.TypeDecimal
	case "boolean":
		return datasource.TypeBoolean
	case "string", "varchar", "char":
		return datasource.TypeString
	case "varbinary", "binary":
		return datasource.TypeBinary
	case "date":
		return datasource.TypeDate
	case "timestamp", "timestamp with time zone":
		return datasource.TypeTimestamp
	case "array", "map", "row", "struct", "json":
		return datasource.TypeJSON
	}
	return datasource.TypeUnknown
}

type tableKey struct{ schema, name string }

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	var tables []datasource.Table
	index := map[tableKey]int{}
	err := each(ctx, c.db, `SELECT table_schema, table_name, table_type
FROM information_schema.tables WHERE table_schema <> 'information_schema' ORDER BY 1, 2`, func(r *sql.Rows) error {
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
		if strings.Contains(strings.ToUpper(typ), "VIEW") {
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
FROM information_schema.columns WHERE table_schema <> 'information_schema' ORDER BY 1, 2, 3`, func(r *sql.Rows) error {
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
