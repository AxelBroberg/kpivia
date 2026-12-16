// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package mssql connects Kpivia to Microsoft SQL Server and Azure SQL
// through go-mssqldb.
//
// SQL Server has no read-only session mode, so this connector does not
// claim the ReadOnly capability: give Kpivia a login with only
// db_datareader (and VIEW DEFINITION for introspection). As a second line
// of defence every query runs in a transaction that is always rolled back,
// and the connection declares ApplicationIntent=ReadOnly so availability
// groups route it to a readable secondary. Cancelling a query sends a TDS
// attention signal, which stops it on the server.
package mssql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "mssql"

// Option keys.
const (
	// OptionInstance names a SQL Server instance; the port must then be
	// set explicitly (the SQL Browser UDP lookup is not used).
	OptionInstance = "instance"
)

// Connector implements datasource.Connector for SQL Server.
type Connector struct{}

// New returns the SQL Server connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "SQL Server / Azure SQL",
		Dialect:     "mssql",
		DefaultPort: 1433,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true,
			Cancel: true, Schemas: true, ForeignKeys: true,
		},
		Options: []datasource.Option{
			{Key: OptionInstance, Description: "named instance (set the port explicitly)"},
		},
	}
}

// hostDialer makes go-mssqldb hand the unresolved host name to our dialer,
// so the egress policy (or the SSH bastion) does the resolution.
type hostDialer struct {
	datasource.Dialer
	host string
}

func (d hostDialer) HostName() string { return d.host }

func (d hostDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return d.Dialer.DialContext(ctx, network, addr)
}

// Open implements datasource.Connector.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	l := cfg.Limits.WithDefaults()
	port := cfg.Port
	if port == 0 {
		port = 1433
	}
	q := url.Values{}
	q.Set("database", cfg.Database)
	q.Set("app name", "kpivia")
	if cfg.Database != "" {
		// The driver requires a database with ReadOnly intent.
		q.Set("ApplicationIntent", "ReadOnly")
	}
	q.Set("dial timeout", strconv.Itoa(int(l.ConnectTimeout.Seconds())))
	q.Set("protocol", "tcp")
	mode := cfg.TLS.EffectiveMode()
	switch mode {
	case datasource.TLSDisable:
		q.Set("encrypt", "disable")
	case datasource.TLSRequire:
		q.Set("encrypt", "true")
		q.Set("TrustServerCertificate", "true")
	default:
		q.Set("encrypt", "true")
	}
	u := &url.URL{
		Scheme:   "sqlserver",
		User:     url.UserPassword(cfg.Username, cfg.Password),
		Host:     net.JoinHostPort(cfg.Host, strconv.Itoa(port)),
		RawQuery: q.Encode(),
	}
	if inst := cfg.Options[OptionInstance]; inst != "" {
		u.Path = "/" + inst
	}
	p, err := msdsn.Parse(u.String())
	if err != nil {
		// The parser's errors do not include the password.
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	if mode == datasource.TLSVerifyCA || mode == datasource.TLSVerifyFull {
		tc, err := cfg.TLS.Build(cfg.Host)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
		}
		p.TLSConfig = tc
	}
	connector := mssqldb.NewConnectorConfig(p)
	connector.Dialer = hostDialer{Dialer: env.Dialer, host: cfg.Host}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db}, nil
}

type conn struct{ db *sql.DB }

func (c *conn) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

func (c *conn) Close() error { return c.db.Close() }

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	sc, err := c.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	// A connection whose statement was cancelled mid-flight is discarded
	// instead of reused: the driver's attention handling can still be
	// running on it.
	var (
		finished    = make(chan struct{})
		finishOnce  sync.Once
		interrupted atomic.Bool
		ran         = make(chan struct{})
	)
	markFinished := func() { finishOnce.Do(func() { close(finished) }) }
	stop := context.AfterFunc(ctx, func() {
		defer close(ran)
		select {
		case <-finished:
		default:
			interrupted.Store(true)
		}
	})
	// The transaction must not be bound to ctx: on cancellation database/sql
	// would roll back from its own goroutine and close the driver connection,
	// and go-mssqldb (v1.12.0) returns the packet buffer to a shared pool in
	// Close while the rollback's response reader may still be parsing it, so
	// another connection could reuse that memory (microsoft/go-mssqldb#390).
	// Cancellation still interrupts the statement via QueryContext, and
	// release rolls back and discards the connection once the driver is done.
	tx, err := sc.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		stop()
		return nil, errors.Join(err, sqlexec.Discard(sc))
	}
	release := func() error {
		markFinished()
		if !stop() {
			<-ran
		}
		err := tx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			err = nil
		}
		if interrupted.Load() || err != nil {
			return errors.Join(err, sqlexec.Discard(sc))
		}
		return sc.Close()
	}
	return sqlexec.Query(ctx, tx, q, sqlexec.Options{
		MapType: mapType, Normalise: normalise, OnDone: markFinished, OnClose: release,
	})
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	switch ct.DatabaseTypeName() {
	case "TIME":
		return sqlexec.ColumnType{Type: datasource.TypeTime}
	case "SQL_VARIANT", "XML":
		return sqlexec.ColumnType{Type: datasource.TypeString}
	}
	return sqlexec.MapColumnType(ct)
}

// normalise renders UNIQUEIDENTIFIER values (mixed-endian bytes) as their
// canonical text.
func normalise(ct *sql.ColumnType, v any) any {
	if b, ok := v.([]byte); ok && ct.DatabaseTypeName() == "UNIQUEIDENTIFIER" && len(b) == 16 {
		var id mssqldb.UniqueIdentifier
		if err := id.Scan(b); err == nil {
			return id.String()
		}
	}
	return v
}

func columnType(typeName string) datasource.Type {
	switch strings.ToUpper(typeName) {
	case "TIME":
		return datasource.TypeTime
	case "SQL_VARIANT", "XML":
		return datasource.TypeString
	}
	if t, ok := sqlexec.TypeByName(strings.ToUpper(typeName)); ok {
		return t
	}
	return datasource.TypeUnknown
}

func formatType(name string, maxLen, precision, scale int) string {
	switch strings.ToLower(name) {
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", name, precision, scale)
	case "varchar", "char", "varbinary", "binary":
		if maxLen < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLen)
	case "nvarchar", "nchar":
		if maxLen < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLen/2)
	case "datetime2", "datetimeoffset", "time":
		return fmt.Sprintf("%s(%d)", name, scale)
	}
	return name
}

const tablesSQL = `
SELECT s.name, o.name, o.type,
       coalesce((SELECT sum(p.rows) FROM sys.partitions p WHERE p.object_id = o.object_id AND p.index_id IN (0, 1)), -1)
FROM sys.objects o
JOIN sys.schemas s ON s.schema_id = o.schema_id
WHERE o.type IN ('U', 'V') AND o.is_ms_shipped = 0
  AND HAS_PERMS_BY_NAME(quotename(s.name) + '.' + quotename(o.name), 'OBJECT', 'SELECT') = 1
ORDER BY 1, 2`

const columnsSQL = `
SELECT s.name, o.name, c.column_id, c.name, t.name, c.max_length, c.precision, c.scale, c.is_nullable
FROM sys.columns c
JOIN sys.objects o ON o.object_id = c.object_id
JOIN sys.schemas s ON s.schema_id = o.schema_id
JOIN sys.types t ON t.user_type_id = c.user_type_id
WHERE o.type IN ('U', 'V') AND o.is_ms_shipped = 0
ORDER BY 1, 2, 3`

const primaryKeysSQL = `
SELECT s.name, o.name, c.name
FROM sys.indexes i
JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id
JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
JOIN sys.objects o ON o.object_id = i.object_id
JOIN sys.schemas s ON s.schema_id = o.schema_id
WHERE i.is_primary_key = 1
ORDER BY 1, 2, ic.key_ordinal`

const foreignKeysSQL = `
SELECT s.name, o.name, fk.name, pc.name, rs.name, ro.name, rc.name
FROM sys.foreign_keys fk
JOIN sys.foreign_key_columns fkc ON fkc.constraint_object_id = fk.object_id
JOIN sys.objects o ON o.object_id = fk.parent_object_id
JOIN sys.schemas s ON s.schema_id = o.schema_id
JOIN sys.columns pc ON pc.object_id = fkc.parent_object_id AND pc.column_id = fkc.parent_column_id
JOIN sys.objects ro ON ro.object_id = fk.referenced_object_id
JOIN sys.schemas rs ON rs.schema_id = ro.schema_id
JOIN sys.columns rc ON rc.object_id = fkc.referenced_object_id AND rc.column_id = fkc.referenced_column_id
ORDER BY 1, 2, 3, fkc.constraint_column_id`

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	type key struct{ schema, name string }
	var tables []datasource.Table
	index := map[key]int{}
	err := each(ctx, c.db, tablesSQL, func(rows *sql.Rows) error {
		var (
			t   datasource.Table
			typ string
		)
		if err := rows.Scan(&t.Schema, &t.Name, &typ, &t.RowEstimate); err != nil {
			return err
		}
		if !scope.Includes(t.Schema, t.Name) {
			return nil
		}
		t.Kind = datasource.KindTable
		if strings.TrimSpace(typ) == "V" {
			t.Kind = datasource.KindView
		}
		index[key{t.Schema, t.Name}] = len(tables)
		tables = append(tables, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tables: %w", err)
	}
	err = each(ctx, c.db, columnsSQL, func(rows *sql.Rows) error {
		var (
			k                        key
			col                      datasource.Column
			typeName                 string
			maxLen, precision, scale int
		)
		if err := rows.Scan(&k.schema, &k.name, &col.Position, &col.Name, &typeName, &maxLen, &precision, &scale, &col.Nullable); err != nil {
			return err
		}
		if i, ok := index[k]; ok {
			col.DatabaseType = formatType(typeName, maxLen, precision, scale)
			col.Type = columnType(typeName)
			tables[i].Columns = append(tables[i].Columns, col)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("columns: %w", err)
	}
	err = each(ctx, c.db, primaryKeysSQL, func(rows *sql.Rows) error {
		var (
			k   key
			col string
		)
		if err := rows.Scan(&k.schema, &k.name, &col); err != nil {
			return err
		}
		if i, ok := index[k]; ok {
			tables[i].PrimaryKey = append(tables[i].PrimaryKey, col)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("primary keys: %w", err)
	}
	fks := map[string]int{}
	err = each(ctx, c.db, foreignKeysSQL, func(rows *sql.Rows) error {
		var (
			k                     key
			name, col, rs, rt, rc string
		)
		if err := rows.Scan(&k.schema, &k.name, &name, &col, &rs, &rt, &rc); err != nil {
			return err
		}
		i, ok := index[k]
		if !ok {
			return nil
		}
		t := &tables[i]
		fkKey := k.schema + "\x00" + k.name + "\x00" + name
		j, ok := fks[fkKey]
		if !ok {
			j = len(t.ForeignKeys)
			fks[fkKey] = j
			t.ForeignKeys = append(t.ForeignKeys, datasource.ForeignKey{Name: name, ReferencedSchema: rs, ReferencedTable: rt})
		}
		t.ForeignKeys[j].Columns = append(t.ForeignKeys[j].Columns, col)
		t.ForeignKeys[j].ReferencedColumns = append(t.ForeignKeys[j].ReferencedColumns, rc)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("foreign keys: %w", err)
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
