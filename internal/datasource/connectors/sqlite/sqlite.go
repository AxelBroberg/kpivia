// Package sqlite connects Kpivia to SQLite database files through the pure
// Go modernc.org/sqlite driver (no cgo).
//
// Files must live under the server's data directory (Env.DataDir): Config.
// Database is a path relative to it, so a data source can never open an
// arbitrary file on the host. Databases are opened read-only
// (mode=ro and PRAGMA query_only).
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "sqlite"

// Connector implements datasource.Connector for SQLite.
type Connector struct{}

// New returns the SQLite connector.
func New() Connector { return Connector{} }

// Info implements datasource.Connector.
func (Connector) Info() datasource.Info {
	return datasource.Info{
		Kind:        Kind,
		DisplayName: "SQLite",
		Dialect:     "sqlite",
		Capabilities: datasource.Capabilities{
			ReadOnly:    true,
			Cancel:      true,
			ForeignKeys: true,
		},
	}
}

// Open implements datasource.Connector.
func (Connector) Open(_ context.Context, cfg datasource.Config, env datasource.Env) (datasource.Conn, error) {
	path, err := resolvePath(env.DataDir, cfg.Database)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%w: database file: %w", datasource.ErrInvalidConfig, errors.Unwrap(err))
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Set("_query_only", "1")
	q.Set("_busy_timeout", "5000")
	dsn := (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	l := cfg.Limits.WithDefaults()
	db.SetMaxOpenConns(l.MaxOpenConns)
	db.SetMaxIdleConns(l.MaxIdleConns)
	db.SetConnMaxLifetime(l.ConnMaxLifetime)
	return &conn{db: db}, nil
}

// resolvePath confines the database path to dataDir.
func resolvePath(dataDir, name string) (string, error) {
	if dataDir == "" {
		return "", fmt.Errorf("%w: SQLite needs a data directory (KPIVIA_DATA_DIR)", datasource.ErrInvalidConfig)
	}
	if name == "" {
		return "", fmt.Errorf("%w: database file is required", datasource.ErrInvalidConfig)
	}
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("%w: database file must be a relative path inside the data directory", datasource.ErrInvalidConfig)
	}
	root, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return "", fmt.Errorf("%w: data directory: %w", datasource.ErrInvalidConfig, err)
	}
	full, err := filepath.EvalSymlinks(filepath.Join(root, name))
	if err != nil {
		return "", fmt.Errorf("%w: database file %q not found", datasource.ErrInvalidConfig, name)
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%w: database file must be inside the data directory", datasource.ErrInvalidConfig)
	}
	return full, nil
}

type conn struct{ db *sql.DB }

func (c *conn) Ping(ctx context.Context) error {
	var n int
	return c.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&n)
}

func (c *conn) Query(ctx context.Context, q datasource.Query) (datasource.ResultStream, error) {
	return sqlexec.Query(ctx, c.db, q, sqlexec.Options{MapType: mapType, InferUnknown: true})
}

func (c *conn) Close() error { return c.db.Close() }

// mapType applies SQLite's type affinity rules to declared types.
func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	if t, ok := sqlexec.TypeByName(sqlexec.NormaliseTypeName(ct.DatabaseTypeName())); ok {
		if t == datasource.TypeDecimal {
			// SQLite stores NUMERIC/DECIMAL as integers or doubles.
			return sqlexec.ColumnType{Type: datasource.TypeFloat}
		}
		return sqlexec.ColumnType{Type: t}
	}
	return sqlexec.ColumnType{Type: affinity(ct.DatabaseTypeName())}
}

// affinity implements https://www.sqlite.org/datatype3.html#determination_of_column_affinity
// for declared types not in the common name table.
func affinity(decl string) datasource.Type {
	d := strings.ToUpper(decl)
	switch {
	case d == "":
		return datasource.TypeUnknown
	case strings.Contains(d, "INT"):
		return datasource.TypeInteger
	case strings.Contains(d, "CHAR"), strings.Contains(d, "CLOB"), strings.Contains(d, "TEXT"):
		return datasource.TypeString
	case strings.Contains(d, "BLOB"):
		return datasource.TypeBinary
	case strings.Contains(d, "REAL"), strings.Contains(d, "FLOA"), strings.Contains(d, "DOUB"): //nolint:misspell // SQLite affinity rule
		return datasource.TypeFloat
	case strings.Contains(d, "BOOL"):
		return datasource.TypeBoolean
	case strings.Contains(d, "TIMESTAMP"), strings.Contains(d, "DATETIME"):
		return datasource.TypeTimestamp
	case strings.Contains(d, "DATE"):
		return datasource.TypeDate
	}
	return datasource.TypeFloat // NUMERIC affinity
}

func (c *conn) Introspect(ctx context.Context, scope datasource.Scope) (*datasource.Schema, error) {
	rows, err := c.db.QueryContext(ctx,
		`SELECT name, type FROM sqlite_schema
		 WHERE type IN ('table', 'view') AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		 ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var tables []datasource.Table
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if !scope.Includes("", name) {
			continue
		}
		kind := datasource.KindTable
		if typ == "view" {
			kind = datasource.KindView
		}
		tables = append(tables, datasource.Table{Name: name, Kind: kind, RowEstimate: -1})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i := range tables {
		if err := c.describe(ctx, &tables[i]); err != nil {
			return nil, fmt.Errorf("table %q: %w", tables[i].Name, err)
		}
	}
	return &datasource.Schema{Tables: tables}, nil
}

func (c *conn) describe(ctx context.Context, t *datasource.Table) error {
	rows, err := c.db.QueryContext(ctx,
		`SELECT cid, name, type, "notnull", pk FROM pragma_table_info(?) ORDER BY cid`, t.Name)
	if err != nil {
		return err
	}
	type pkCol struct {
		name string
		pos  int
	}
	var pks []pkCol
	for rows.Next() {
		var (
			cid, notNull, pk int
			name, decl       string
		)
		if err := rows.Scan(&cid, &name, &decl, &notNull, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		typ, ok := sqlexec.TypeByName(sqlexec.NormaliseTypeName(decl))
		if !ok {
			typ = affinity(decl)
		} else if typ == datasource.TypeDecimal {
			typ = datasource.TypeFloat
		}
		t.Columns = append(t.Columns, datasource.Column{
			Name: name, DatabaseType: decl, Type: typ, Nullable: notNull == 0 && pk == 0, Position: cid + 1,
		})
		if pk > 0 {
			pks = append(pks, pkCol{name, pk})
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	t.PrimaryKey = make([]string, len(pks))
	for _, p := range pks {
		if p.pos-1 < len(pks) {
			t.PrimaryKey[p.pos-1] = p.name
		}
	}
	if len(pks) == 0 {
		t.PrimaryKey = nil
	}
	if t.Kind != datasource.KindTable {
		return nil
	}
	fkRows, err := c.db.QueryContext(ctx,
		`SELECT id, "table", "from", "to" FROM pragma_foreign_key_list(?) ORDER BY id, seq`, t.Name)
	if err != nil {
		return err
	}
	byID := map[int]int{}
	for fkRows.Next() {
		var (
			id        int
			ref, from string
			to        sql.NullString
		)
		if err := fkRows.Scan(&id, &ref, &from, &to); err != nil {
			_ = fkRows.Close()
			return err
		}
		i, ok := byID[id]
		if !ok {
			i = len(t.ForeignKeys)
			byID[id] = i
			t.ForeignKeys = append(t.ForeignKeys, datasource.ForeignKey{
				Name: fmt.Sprintf("%s_fk%d", t.Name, id), ReferencedTable: ref,
			})
		}
		fk := &t.ForeignKeys[i]
		fk.Columns = append(fk.Columns, from)
		fk.ReferencedColumns = append(fk.ReferencedColumns, to.String) // empty: the referenced primary key
	}
	return errors.Join(fkRows.Err(), fkRows.Close())
}
