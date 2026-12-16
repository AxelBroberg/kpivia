// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package bigquery connects Kpivia to Google BigQuery through its REST API
// with service account authentication. It does not use the Google Cloud
// client libraries, so Kpivia gains no cloud SDK dependencies; api.go is a
// small database/sql driver and the connector reuses
// internal/datasource/sqlexec.
//
// BigQuery has no read-only session mode. Kpivia refuses statements that
// are not queries, but the real protection is the service account: grant it
// only BigQuery Job User on the billing project and BigQuery Data Viewer on
// the datasets to read. Cost is capped per query with maximumBytesBilled
// (the max_bytes_billed option, 100 GiB by default; BigQuery rejects a query
// that would bill more before running it). Cancelling a query cancels the
// job at the source.
package bigquery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "bigquery"

// Option keys.
const (
	OptionServiceAccount = "service_account_json" // service account key file; secret
	OptionDataset        = "dataset"              // default dataset for unqualified tables
	OptionLocation       = "location"             // job location, for example EU
	OptionMaxBytesBilled = "max_bytes_billed"     // per query cost cap in bytes; 0 disables
)

// DefaultMaxBytesBilled caps a query at 100 GiB billed (about 0.6 USD at
// on-demand prices) unless the connection says otherwise.
const DefaultMaxBytesBilled = 100 << 30

const defaultHost = "bigquery.googleapis.com"

// Connector implements datasource.Connector for BigQuery.
type Connector struct{}

// New returns the BigQuery connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "Google BigQuery",
		Dialect:     "bigquery",
		DefaultPort: 443,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: false,
			Cancel: true, Schemas: true, ForeignKeys: false,
		},
		Options: []datasource.Option{
			{Key: OptionServiceAccount, Description: "Service account key file (JSON); give the account BigQuery Job User and Data Viewer only (required)", Secret: true},
			{Key: OptionDataset, Description: "Default dataset for unqualified table names"},
			{Key: OptionLocation, Description: "Job location, for example EU or us-east1; empty lets BigQuery choose"},
			{Key: OptionMaxBytesBilled, Description: "Reject queries that would bill more than this many bytes; default 107374182400 (100 GiB), 0 for no limit"},
		},
	}
}

// Open implements datasource.Connector. cfg.Database is the project ID that
// runs and bills queries.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	project := strings.TrimSpace(cfg.Database)
	if project == "" || strings.ContainsAny(project, "/?#% ") {
		return nil, fmt.Errorf("%w: database must be the BigQuery project ID", datasource.ErrInvalidConfig)
	}
	insecure := cfg.TLS.Mode == datasource.TLSDisable // development and tests only
	sa, key, err := parseServiceAccount(cfg.Options[OptionServiceAccount], insecure)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	maxBytes := int64(DefaultMaxBytesBilled)
	if v := strings.TrimSpace(cfg.Options[OptionMaxBytesBilled]); v != "" {
		maxBytes, err = strconv.ParseInt(v, 10, 64)
		if err != nil || maxBytes < 0 {
			return nil, fmt.Errorf("%w: %s must be a non-negative number of bytes", datasource.ErrInvalidConfig, OptionMaxBytesBilled)
		}
	}
	tlsCfg, err := cfg.TLS.Build(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	host := cfg.Host
	if host == "" {
		host = defaultHost
	}
	scheme := "https"
	if insecure {
		scheme = "http"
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
	hc := &http.Client{Transport: tr}
	ac := apiConfig{
		baseURL: scheme + "://" + datasource.Config{Host: host, Port: cfg.Port}.Address(443),
		tokens:  &tokenSource{sa: sa, key: key, http: hc},
		http:    hc, project: project, dataset: cfg.Options[OptionDataset],
		location: cfg.Options[OptionLocation], maxBytes: maxBytes, timeout: l.StatementTimeout,
	}
	db := sql.OpenDB(&apiConnector{cfg: ac})
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, api: &apiConn{cfg: ac}, project: project, tr: tr}, nil
}

type conn struct {
	db      *sql.DB
	api     *apiConn
	project string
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
	case "INTEGER", "INT64":
		return sqlexec.ColumnType{Type: datasource.TypeInteger}
	case "FLOAT", "FLOAT64":
		return sqlexec.ColumnType{Type: datasource.TypeFloat}
	case "NUMERIC":
		p, s, ok := ct.DecimalSize()
		if !ok {
			p, s = 38, 9
		}
		return sqlexec.ColumnType{Type: datasource.TypeDecimal, Precision: int32(min(p, 38)), Scale: int32(min(s, 38))} // #nosec G115 -- clamped
	case "BOOLEAN", "BOOL":
		return sqlexec.ColumnType{Type: datasource.TypeBoolean}
	case "DATE":
		return sqlexec.ColumnType{Type: datasource.TypeDate}
	case "TIME":
		return sqlexec.ColumnType{Type: datasource.TypeTime}
	case "DATETIME", "TIMESTAMP":
		return sqlexec.ColumnType{Type: datasource.TypeTimestamp}
	case "BYTES":
		return sqlexec.ColumnType{Type: datasource.TypeBinary}
	case "JSON", "RECORD", "STRUCT", "ARRAY":
		return sqlexec.ColumnType{Type: datasource.TypeJSON}
	}
	return sqlexec.ColumnType{Type: datasource.TypeString} // STRING, BIGNUMERIC, GEOGRAPHY, INTERVAL, RANGE
}

// columnType maps INFORMATION_SCHEMA.COLUMNS.data_type onto logical types.
func columnType(dataType string) datasource.Type {
	t := strings.ToUpper(strings.TrimSpace(dataType))
	if strings.HasPrefix(t, "ARRAY<") || strings.HasPrefix(t, "STRUCT<") {
		return datasource.TypeJSON
	}
	if i := strings.IndexByte(t, '('); i >= 0 {
		t = strings.TrimSpace(t[:i]) // NUMERIC(10, 2), STRING(10)
	}
	switch t {
	case "INT64", "INT", "SMALLINT", "INTEGER", "BIGINT", "TINYINT", "BYTEINT":
		return datasource.TypeInteger
	case "FLOAT64":
		return datasource.TypeFloat
	case "NUMERIC", "DECIMAL":
		return datasource.TypeDecimal
	case "BOOL", "BOOLEAN":
		return datasource.TypeBoolean
	case "STRING":
		return datasource.TypeString
	case "BYTES":
		return datasource.TypeBinary
	case "DATE":
		return datasource.TypeDate
	case "TIME":
		return datasource.TypeTime
	case "DATETIME", "TIMESTAMP":
		return datasource.TypeTimestamp
	case "JSON":
		return datasource.TypeJSON
	}
	return datasource.TypeUnknown
}

func quote(s string) string {
	return "`" + strings.NewReplacer("\\", "\\\\", "`", "\\`").Replace(s) + "`"
}

type tableKey struct{ schema, name string }

// datasets lists the dataset IDs of the project through datasets.list.
func (c *conn) datasets(ctx context.Context) ([]string, error) {
	var out []string
	token := ""
	for page := 0; page < 100; page++ {
		q := url.Values{"maxResults": {"1000"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		var res struct {
			Datasets []struct {
				DatasetReference struct {
					DatasetID string `json:"datasetId"`
				} `json:"datasetReference"`
			} `json:"datasets"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := c.api.do(ctx, http.MethodGet, "/bigquery/v2/projects/"+url.PathEscape(c.project)+"/datasets", q, nil, &res); err != nil {
			return nil, err
		}
		for _, d := range res.Datasets {
			out = append(out, d.DatasetReference.DatasetID)
		}
		if res.NextPageToken == "" {
			break
		}
		token = res.NextPageToken
	}
	return out, nil
}

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	sets, err := c.datasets(ctx)
	if err != nil {
		return nil, fmt.Errorf("datasets: %w", err)
	}
	var tables []datasource.Table
	for _, ds := range sets {
		if len(scope.Schemas) > 0 && !contains(scope.Schemas, ds) {
			continue
		}
		prefix := quote(c.project) + "." + quote(ds) + ".INFORMATION_SCHEMA."
		index := map[tableKey]int{}
		err := each(ctx, c.db, `SELECT table_name, table_type FROM `+prefix+`TABLES ORDER BY 1`, func(r *sql.Rows) error {
			var t datasource.Table
			var typ string
			if err := r.Scan(&t.Name, &typ); err != nil {
				return err
			}
			if !scope.Includes(ds, t.Name) {
				return nil
			}
			t.Schema, t.RowEstimate = ds, -1
			switch typ {
			case "VIEW":
				t.Kind = datasource.KindView
			case "MATERIALIZED VIEW": //nolint:misspell // BigQuery table_type value
				t.Kind = datasource.KindMaterialisedView
			default:
				t.Kind = datasource.KindTable
			}
			index[tableKey{ds, t.Name}] = len(tables)
			tables = append(tables, t)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("tables of %s: %w", ds, err)
		}
		if len(index) == 0 {
			continue
		}
		err = each(ctx, c.db, `SELECT table_name, ordinal_position, column_name, data_type, is_nullable = 'YES'
FROM `+prefix+`COLUMNS ORDER BY 1, 2`, func(r *sql.Rows) error {
			var (
				table string
				col   datasource.Column
			)
			if err := r.Scan(&table, &col.Position, &col.Name, &col.DatabaseType, &col.Nullable); err != nil {
				return err
			}
			if i, ok := index[tableKey{ds, table}]; ok {
				col.Type = columnType(col.DatabaseType)
				tables[i].Columns = append(tables[i].Columns, col)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("columns of %s: %w", ds, err)
		}
	}
	return &datasource.Schema{Tables: tables}, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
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
