// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package oracle connects Kpivia to Oracle Database 19c and later (including
// Autonomous Database and Oracle Database 23ai Free) through the pure Go
// driver github.com/sijms/go-ora (MIT). No Oracle client libraries are
// needed.
//
// The Oracle driver has no read-only session, so every statement must start
// with SELECT or WITH (checked by Kpivia) and runs in a transaction that
// starts with SET TRANSACTION READ ONLY and is rolled back afterwards. The
// real protection is the database account: give it CREATE SESSION and
// SELECT on the schemas to read, nothing else. Cancelling a query sends an
// Oracle break to the server, which stops the statement at the source.
package oracle

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	go_ora "github.com/sijms/go-ora/v2"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "oracle"

// ErrNotReadOnly is returned for statements that are not queries.
var ErrNotReadOnly = errors.New("oracle: only SELECT and WITH statements are allowed")

// Connector implements datasource.Connector for Oracle Database.
type Connector struct{}

// New returns the Oracle connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "Oracle Database",
		Dialect:     "oracle",
		DefaultPort: 1521,
		Capabilities: datasource.Capabilities{
			Network: true, TLS: true, SSHTunnel: true, ReadOnly: true,
			Cancel: true, Schemas: true, ForeignKeys: true,
		},
	}
}

// Open implements datasource.Connector. cfg.Database is the service name
// (for example FREEPDB1 or myservice.example.com), not the SID.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	if cfg.Host == "" {
		return nil, fmt.Errorf("%w: host is required", datasource.ErrInvalidConfig)
	}
	if cfg.Database == "" {
		return nil, fmt.Errorf("%w: database must be the Oracle service name", datasource.ErrInvalidConfig)
	}
	if cfg.Username == "" {
		return nil, fmt.Errorf("%w: username is required", datasource.ErrInvalidConfig)
	}
	l := cfg.Limits.WithDefaults()
	tlsCfg, err := cfg.TLS.Build(cfg.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", datasource.ErrInvalidConfig, err)
	}
	port := cfg.Port
	if port == 0 {
		port = 1521
	}
	opts := map[string]string{
		"CONNECT TIMEOUT": fmt.Sprint(int(l.ConnectTimeout.Seconds())),
		"PREFETCH_ROWS":   "1000",
	}
	if tlsCfg != nil {
		opts["SSL"] = "true"
		opts["SSL VERIFY"] = "true"
	}
	oc, ok := go_ora.NewConnector(go_ora.BuildUrl(cfg.Host, port, cfg.Database, cfg.Username, cfg.Password, opts)).(*go_ora.OracleConnector)
	if !ok {
		return nil, errors.New("oracle: unexpected driver connector")
	}
	oc.Dialer(env.Dialer)
	if tlsCfg != nil {
		oc.WithTLSConfig(tlsCfg)
	}
	db := sql.OpenDB(&sessionConnector{Connector: oc})
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db}, nil
}

// sessionSQL pins the session to UTC and to ISO date formats, so that DATE
// and TIMESTAMP values and string-to-date conversions do not depend on the
// server's or the account's NLS settings.
const sessionSQL = `ALTER SESSION SET TIME_ZONE = 'UTC'
 NLS_DATE_FORMAT = 'YYYY-MM-DD HH24:MI:SS'
 NLS_TIMESTAMP_FORMAT = 'YYYY-MM-DD HH24:MI:SS.FF'
 NLS_TIMESTAMP_TZ_FORMAT = 'YYYY-MM-DD HH24:MI:SS.FF TZH:TZM'
 NLS_NUMERIC_CHARACTERS = '.,'`

// sessionConnector applies sessionSQL on every new connection.
type sessionConnector struct{ driver.Connector }

func (c *sessionConnector) Connect(ctx context.Context) (driver.Conn, error) {
	dc, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	ex, ok := dc.(driver.ExecerContext)
	if !ok {
		_ = dc.Close()
		return nil, errors.New("oracle: driver connection cannot execute statements")
	}
	if _, err := ex.ExecContext(ctx, sessionSQL, nil); err != nil {
		_ = dc.Close()
		return nil, fmt.Errorf("oracle: set session formats: %w", err)
	}
	return dc, nil
}

type conn struct {
	db   *sql.DB
	once sync.Once
}

func (c *conn) Ping(ctx context.Context) error { return c.db.PingContext(ctx) }

func (c *conn) Close() error {
	var err error
	c.once.Do(func() { err = c.db.Close() })
	return err
}

// checkReadOnly accepts statements that start with SELECT or WITH, after
// comments and parentheses.
func checkReadOnly(query string) error {
	q := strings.TrimLeft(query, " \t\r\n(")
	for strings.HasPrefix(q, "--") || strings.HasPrefix(q, "/*") {
		var rest string
		var ok bool
		if strings.HasPrefix(q, "/*") {
			_, rest, ok = strings.Cut(q, "*/")
		} else {
			_, rest, ok = strings.Cut(q, "\n")
		}
		if !ok {
			return ErrNotReadOnly
		}
		q = strings.TrimLeft(rest, " \t\r\n(")
	}
	up := strings.ToUpper(q)
	for _, p := range []string{"SELECT", "WITH"} {
		if strings.HasPrefix(up, p) && (len(up) == len(p) || !isIdentChar(up[len(p)])) {
			return nil
		}
	}
	return ErrNotReadOnly
}

func isIdentChar(b byte) bool {
	return b == '_' || b == '$' || b == '#' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z')
}

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	if err := checkReadOnly(q.SQL); err != nil {
		return nil, err
	}
	// go-ora cannot start a read-only transaction through database/sql, so
	// open a normal one and make it read only before the query. The
	// transaction must not end when ctx is cancelled: database/sql would roll
	// it back on its own goroutine while go-ora is still breaking the
	// statement, which go-ora does not synchronise. go-ora's own context
	// handling interrupts the statement at the server.
	sc, err := c.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := sc.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return nil, errors.Join(err, sc.Close())
	}
	if _, err := tx.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
		return nil, errors.Join(err, c.release(ctx, sc, tx))
	}
	rs, err := sqlexec.Query(ctx, tx, q, sqlexec.Options{
		MapType: mapType,
		OnClose: func() error { return c.release(ctx, sc, tx) },
	})
	if err != nil {
		return nil, errors.Join(err, c.release(ctx, sc, tx))
	}
	return rs, nil
}

// release ends the transaction and returns the connection. After a
// cancellation the statement was interrupted, so the connection is closed
// instead of being reused; the server rolls back.
func (c *conn) release(ctx context.Context, sc *sql.Conn, tx *sql.Tx) error {
	err := tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) || ctx.Err() != nil {
		err = nil
	}
	if ctx.Err() != nil {
		return errors.Join(err, sqlexec.Discard(sc))
	}
	return errors.Join(err, sc.Close())
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	name := strings.ToUpper(ct.DatabaseTypeName())
	switch name {
	case "NUMBER", "NUMERIC", "DECIMAL":
		p, s, ok := ct.DecimalSize()
		if ok && s == 0 && p > 0 && p <= 18 {
			return sqlexec.ColumnType{Type: datasource.TypeInteger}
		}
		if !ok || p <= 0 {
			p, s = 38, 10
		}
		return sqlexec.ColumnType{Type: datasource.TypeDecimal, Precision: int32(min(p, 38)), Scale: int32(max(0, min(s, 38)))} // #nosec G115 -- clamped
	case "IBFLOAT", "IBDOUBLE", "BINARY_FLOAT", "BINARY_DOUBLE", "FLOAT":
		return sqlexec.ColumnType{Type: datasource.TypeFloat}
	case "DATE", "TIMESTAMP", "TIMESTAMPDTY", "TIMESTAMPTZ_DTY", "TIMESTAMPLTZ_DTY", "TimeStampTZ", "TimeStampLTZ", "TIMESTAMP WITH TIME ZONE", "TIMESTAMP WITH LOCAL TIME ZONE":
		return sqlexec.ColumnType{Type: datasource.TypeTimestamp}
	case "RAW", "LongRaw", "LONG RAW", "BLOB", "OCIBlobLocator", "OCIFileLocator":
		return sqlexec.ColumnType{Type: datasource.TypeBinary}
	case "BOOLEAN":
		return sqlexec.ColumnType{Type: datasource.TypeBoolean}
	case "JSON":
		return sqlexec.ColumnType{Type: datasource.TypeJSON}
	}
	if strings.HasPrefix(name, "TIMESTAMP") {
		return sqlexec.ColumnType{Type: datasource.TypeTimestamp}
	}
	return sqlexec.MapColumnType(ct)
}

var (
	reTimestamp = regexp.MustCompile(`^TIMESTAMP`)
	reInterval  = regexp.MustCompile(`^INTERVAL`)
)

// columnType maps ALL_TAB_COLUMNS values onto logical types.
func columnType(dataType string, precision, scale sql.NullInt64) datasource.Type {
	t := strings.ToUpper(strings.TrimSpace(dataType))
	switch {
	case reTimestamp.MatchString(t):
		return datasource.TypeTimestamp
	case reInterval.MatchString(t):
		return datasource.TypeString
	}
	switch t {
	case "NUMBER":
		if precision.Valid && scale.Valid && scale.Int64 == 0 && precision.Int64 <= 18 {
			return datasource.TypeInteger
		}
		return datasource.TypeDecimal
	case "FLOAT", "BINARY_FLOAT", "BINARY_DOUBLE":
		return datasource.TypeFloat
	case "DATE":
		return datasource.TypeTimestamp // an Oracle DATE has a time of day
	case "BOOLEAN":
		return datasource.TypeBoolean
	case "RAW", "LONG RAW", "BLOB", "BFILE":
		return datasource.TypeBinary
	case "JSON":
		return datasource.TypeJSON
	case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR", "CLOB", "NCLOB", "LONG", "ROWID", "UROWID", "XMLTYPE":
		return datasource.TypeString
	}
	return datasource.TypeUnknown
}

// databaseType renders the type as Oracle shows it, with precision.
func databaseType(dataType string, precision, scale sql.NullInt64) string {
	if strings.ToUpper(dataType) == "NUMBER" && precision.Valid {
		if scale.Valid && scale.Int64 != 0 {
			return fmt.Sprintf("NUMBER(%d,%d)", precision.Int64, scale.Int64)
		}
		return fmt.Sprintf("NUMBER(%d)", precision.Int64)
	}
	return dataType
}

// inScope matches names exactly, or in lower case: Oracle stores unquoted
// names in upper case, but users type them in lower case.
func inScope(scope datasource.Scope, schema, table string) bool {
	return scope.Includes(schema, table) || scope.Includes(strings.ToLower(schema), strings.ToLower(table))
}

type tableKey struct{ schema, name string }

// userSchemas limits introspection to schemas the database does not
// maintain itself (SYS, SYSTEM, ...).
const userSchemas = `(SELECT username FROM all_users WHERE oracle_maintained = 'N')`

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	var tables []datasource.Table
	index := map[tableKey]int{}
	err := each(ctx, c.db, `
SELECT t.owner, t.table_name, 'TABLE', t.num_rows, tc.comments
FROM all_tables t
LEFT JOIN all_tab_comments tc ON tc.owner = t.owner AND tc.table_name = t.table_name
WHERE t.owner IN `+userSchemas+` AND t.nested = 'NO' AND t.iot_name IS NULL
UNION ALL
SELECT v.owner, v.view_name, 'VIEW', NULL, tc.comments
FROM all_views v
LEFT JOIN all_tab_comments tc ON tc.owner = v.owner AND tc.table_name = v.view_name
WHERE v.owner IN `+userSchemas+`
ORDER BY 1, 2`, func(r *sql.Rows) error {
		var (
			t        datasource.Table
			typ      string
			rows     sql.NullFloat64
			comments sql.NullString
		)
		if err := r.Scan(&t.Schema, &t.Name, &typ, &rows, &comments); err != nil {
			return err
		}
		if !inScope(scope, t.Schema, t.Name) {
			return nil
		}
		t.Kind = datasource.KindTable
		if typ == "VIEW" {
			t.Kind = datasource.KindView
		}
		t.RowEstimate = -1
		if rows.Valid {
			t.RowEstimate = int64(rows.Float64)
		}
		t.Comment = comments.String
		index[tableKey{t.Schema, t.Name}] = len(tables)
		tables = append(tables, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tables: %w", err)
	}
	err = each(ctx, c.db, `
SELECT c.owner, c.table_name, c.column_id, c.column_name, c.data_type, c.data_precision, c.data_scale,
       CASE c.nullable WHEN 'Y' THEN 1 ELSE 0 END, cc.comments
FROM all_tab_cols c
LEFT JOIN all_col_comments cc ON cc.owner = c.owner AND cc.table_name = c.table_name AND cc.column_name = c.column_name
WHERE c.owner IN `+userSchemas+` AND c.hidden_column = 'NO'
ORDER BY c.owner, c.table_name, c.column_id`, func(r *sql.Rows) error {
		var (
			k         tableKey
			col       datasource.Column
			precision sql.NullInt64
			scale     sql.NullInt64
			nullable  int
			comments  sql.NullString
			dataType  string
		)
		if err := r.Scan(&k.schema, &k.name, &col.Position, &col.Name, &dataType, &precision, &scale, &nullable, &comments); err != nil {
			return err
		}
		i, ok := index[k]
		if !ok {
			return nil
		}
		col.Position = len(tables[i].Columns) + 1
		col.Nullable = nullable == 1
		col.Comment = comments.String
		col.DatabaseType = databaseType(dataType, precision, scale)
		col.Type = columnType(dataType, precision, scale)
		tables[i].Columns = append(tables[i].Columns, col)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("columns: %w", err)
	}
	if err := c.constraints(ctx, tables, index); err != nil {
		return nil, err
	}
	return &datasource.Schema{Tables: tables}, nil
}

// constraints fills primary and foreign keys.
func (c *conn) constraints(ctx context.Context, tables []datasource.Table, index map[tableKey]int) error {
	err := each(ctx, c.db, `
SELECT k.owner, k.table_name, k.column_name
FROM all_constraints c
JOIN all_cons_columns k ON k.owner = c.owner AND k.constraint_name = c.constraint_name
WHERE c.constraint_type = 'P' AND c.owner IN `+userSchemas+`
ORDER BY k.owner, k.table_name, k.position`, func(r *sql.Rows) error {
		var k tableKey
		var col string
		if err := r.Scan(&k.schema, &k.name, &col); err != nil {
			return err
		}
		if i, ok := index[k]; ok {
			tables[i].PrimaryKey = append(tables[i].PrimaryKey, col)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("primary keys: %w", err)
	}
	type fkKey struct {
		tableKey
		name string
	}
	fks := map[fkKey]*datasource.ForeignKey{}
	var order []fkKey
	err = each(ctx, c.db, `
SELECT c.owner, c.table_name, c.constraint_name, k.column_name, rk.owner, rk.table_name, rk.column_name
FROM all_constraints c
JOIN all_cons_columns k ON k.owner = c.owner AND k.constraint_name = c.constraint_name
JOIN all_cons_columns rk ON rk.owner = c.r_owner AND rk.constraint_name = c.r_constraint_name AND rk.position = k.position
WHERE c.constraint_type = 'R' AND c.owner IN `+userSchemas+`
ORDER BY c.owner, c.table_name, c.constraint_name, k.position`, func(r *sql.Rows) error {
		var (
			k                    fkKey
			col, rSchema, rTable string
			rCol                 string
		)
		if err := r.Scan(&k.schema, &k.tableKey.name, &k.name, &col, &rSchema, &rTable, &rCol); err != nil {
			return err
		}
		fk, ok := fks[k]
		if !ok {
			fk = &datasource.ForeignKey{Name: k.name, ReferencedSchema: rSchema, ReferencedTable: rTable}
			fks[k] = fk
			order = append(order, k)
		}
		fk.Columns = append(fk.Columns, col)
		fk.ReferencedColumns = append(fk.ReferencedColumns, rCol)
		return nil
	})
	if err != nil {
		return fmt.Errorf("foreign keys: %w", err)
	}
	for _, k := range order {
		if i, ok := index[k.tableKey]; ok {
			tables[i].ForeignKeys = append(tables[i].ForeignKeys, *fks[k])
		}
	}
	return nil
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
