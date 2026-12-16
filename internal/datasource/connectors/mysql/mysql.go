// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package mysql connects Kpivia to MySQL and MariaDB (and compatibles such
// as Amazon Aurora MySQL, PlanetScale and TiDB) through go-sql-driver/mysql.
//
// Every query runs on a session reset to SET SESSION TRANSACTION READ ONLY
// (so implicitly committing DDL is refused too), inside its own START
// TRANSACTION READ ONLY transaction that is rolled back afterwards;
// multi-statements and LOAD DATA LOCAL INFILE are
// disabled. Cancelling a query issues KILL QUERY for its connection, so it
// stops on the server rather than running on after the client gives up.
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "mysql"

// Connector implements datasource.Connector for MySQL and MariaDB.
type Connector struct{}

// New returns the MySQL connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "MySQL / MariaDB",
		Dialect:     "mysql",
		DefaultPort: 3306,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: true,
			Cancel: true, Schemas: true, ForeignKeys: true,
		},
	}
}

// Open implements datasource.Connector.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	l := cfg.Limits.WithDefaults()
	mc := mysql.NewConfig()
	mc.Net = "tcp"
	mc.Addr = cfg.Address(3306)
	mc.User = cfg.Username
	mc.Passwd = cfg.Password
	mc.DBName = cfg.Database
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.Timeout = l.ConnectTimeout
	mc.MultiStatements = false
	mc.InterpolateParams = false
	mc.AllowAllFiles = false
	mc.AllowNativePasswords = true
	mc.CheckConnLiveness = true
	mc.DialFunc = env.Dialer.DialContext
	tlsCfg, err := cfg.TLS.Build(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	mc.TLS = tlsCfg
	if tlsCfg == nil {
		mc.AllowCleartextPasswords = false
	}
	mc.Params = map[string]string{"time_zone": "'+00:00'"}
	connector, err := mysql.NewConnector(mc)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(l.MaxOpenConns + 1) // one spare for KILL QUERY
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db, killTimeout: l.ConnectTimeout}, nil
}

type conn struct {
	db          *sql.DB
	killTimeout time.Duration
}

func (c *conn) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

func (c *conn) Close() error { return c.db.Close() }

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	sc, err := c.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	// DDL commits implicitly and would escape the READ ONLY transaction, so
	// the session default must be read-only too. Reset it on every query: a
	// previous statement on this pooled connection may have changed it.
	if _, err := sc.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY"); err != nil {
		_ = sc.Close()
		return nil, err
	}
	var id int64
	if err := sc.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&id); err != nil {
		_ = sc.Close()
		return nil, err
	}
	// The query context is cancelled when the stream is closed early, the
	// caller cancels or the statement timeout fires. Kill the statement on
	// the server in all three cases; it is a no-op once it has finished.
	var (
		finished   = make(chan struct{})
		finishOnce sync.Once
		killed     = make(chan struct{})
		killIssued bool
	)
	markFinished := func() { finishOnce.Do(func() { close(finished) }) }
	stop := context.AfterFunc(ctx, func() {
		defer close(killed)
		select {
		case <-finished:
			return
		default:
		}
		killIssued = true
		c.kill(id)
	})
	tx, err := sc.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		if !stop() {
			<-killed
		}
		return nil, errors.Join(err, sqlexec.Discard(sc))
	}
	release := func() error {
		markFinished()
		if !stop() {
			<-killed // killIssued is now safe to read
		}
		err := tx.Rollback()
		if errors.Is(err, sql.ErrTxDone) {
			err = nil
		}
		if killIssued {
			// A KILL QUERY that arrives after the statement ended would
			// interrupt the next statement on this connection: discard it.
			return errors.Join(err, sqlexec.Discard(sc))
		}
		return errors.Join(err, sc.Close())
	}
	return sqlexec.Query(ctx, tx, q, sqlexec.Options{MapType: mapType, OnDone: markFinished, OnClose: release})
}

// kill stops the statement running on connection id from a separate
// connection. A user may always kill its own connections' queries.
func (c *conn) kill(id int64) {
	ctx, cancel := context.WithTimeout(context.Background(), c.killTimeout)
	defer cancel()
	_, _ = c.db.ExecContext(ctx, fmt.Sprintf("KILL QUERY %d", id))
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	switch ct.DatabaseTypeName() {
	case "YEAR":
		return sqlexec.ColumnType{Type: datasource.TypeInteger}
	case "GEOMETRY":
		return sqlexec.ColumnType{Type: datasource.TypeBinary}
	}
	return sqlexec.MapColumnType(ct)
}

// columnType maps information_schema DATA_TYPE / COLUMN_TYPE values.
func columnType(dataType, columnType string) datasource.Type {
	dt := strings.ToUpper(dataType)
	if strings.Contains(strings.ToLower(columnType), "unsigned") && dt == "BIGINT" {
		return datasource.TypeDecimal
	}
	switch dt {
	case "TIME":
		return datasource.TypeTime
	case "YEAR":
		return datasource.TypeInteger
	case "BIT":
		if columnType == "bit(1)" {
			return datasource.TypeBoolean
		}
		return datasource.TypeInteger
	}
	if t, ok := sqlexec.TypeByName(dt); ok {
		return t
	}
	return datasource.TypeUnknown
}

const systemSchemas = `('mysql', 'information_schema', 'performance_schema', 'sys')`

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Limit to the configured database when there is one.
	filter := "TABLE_SCHEMA NOT IN " + systemSchemas
	var args []any
	var db sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&db); err != nil {
		return nil, err
	}
	if db.Valid && db.String != "" {
		filter = "TABLE_SCHEMA = ?"
		args = []any{db.String}
	}

	type key struct{ schema, name string }
	var tables []datasource.Table
	index := map[key]int{}
	err = each(ctx, tx, `SELECT TABLE_SCHEMA, TABLE_NAME, TABLE_TYPE, coalesce(TABLE_COMMENT, ''), coalesce(TABLE_ROWS, -1)
		FROM information_schema.TABLES WHERE `+filter+` ORDER BY 1, 2`, args, func(rows *sql.Rows) error {
		var (
			t   datasource.Table
			typ string
		)
		if err := rows.Scan(&t.Schema, &t.Name, &typ, &t.Comment, &t.RowEstimate); err != nil {
			return err
		}
		if !scope.Includes(t.Schema, t.Name) {
			return nil
		}
		t.Kind = datasource.KindTable
		if typ == "VIEW" {
			t.Kind = datasource.KindView
			t.Comment = "" // MySQL puts "VIEW" here
		}
		index[key{t.Schema, t.Name}] = len(tables)
		tables = append(tables, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tables: %w", err)
	}
	err = each(ctx, tx, `SELECT TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME, ORDINAL_POSITION, DATA_TYPE, COLUMN_TYPE,
			IS_NULLABLE = 'YES', coalesce(COLUMN_COMMENT, ''), COLUMN_KEY = 'PRI'
		FROM information_schema.COLUMNS WHERE `+filter+` ORDER BY 1, 2, 4`, args, func(rows *sql.Rows) error {
		var (
			k        key
			col      datasource.Column
			dataType string
			pk       bool
		)
		if err := rows.Scan(&k.schema, &k.name, &col.Name, &col.Position, &dataType, &col.DatabaseType, &col.Nullable, &col.Comment, &pk); err != nil {
			return err
		}
		i, ok := index[k]
		if !ok {
			return nil
		}
		col.Type = columnType(dataType, col.DatabaseType)
		tables[i].Columns = append(tables[i].Columns, col)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("columns: %w", err)
	}
	fks := map[string]int{}
	err = each(ctx, tx, `SELECT TABLE_SCHEMA, TABLE_NAME, CONSTRAINT_NAME, COLUMN_NAME,
			coalesce(REFERENCED_TABLE_SCHEMA, ''), coalesce(REFERENCED_TABLE_NAME, ''), coalesce(REFERENCED_COLUMN_NAME, '')
		FROM information_schema.KEY_COLUMN_USAGE
		WHERE `+filter+` AND (CONSTRAINT_NAME = 'PRIMARY' OR REFERENCED_TABLE_NAME IS NOT NULL)
		ORDER BY 1, 2, 3, ORDINAL_POSITION`, args, func(rows *sql.Rows) error {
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
		if name == "PRIMARY" {
			t.PrimaryKey = append(t.PrimaryKey, col)
			return nil
		}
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
		return nil, fmt.Errorf("keys: %w", err)
	}
	return &datasource.Schema{Tables: tables}, nil
}

func each(ctx context.Context, tx *sql.Tx, query string, args []any, fn func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query, args...)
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
