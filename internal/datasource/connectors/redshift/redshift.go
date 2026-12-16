// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package redshift connects Kpivia to Amazon Redshift (provisioned clusters
// and Serverless workgroups) over its PostgreSQL wire protocol. It reuses
// the postgres connector for connection handling, read-only transactions,
// cancellation and result streaming, and replaces what Redshift does not
// support: the default_transaction_read_only startup parameter and the
// pg_catalog queries used for introspection (Redshift offers SVV_* views).
//
// Authentication is database user and password over TLS. IAM and
// federated sign-in (temporary credentials from GetClusterCredentials)
// need the AWS SDK and are tracked as a follow-up; until then create a
// dedicated read-only database user.
package redshift

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/connectors/postgres"
	"github.com/AxelBroberg/kpivia/internal/datasource/sqlexec"
)

// Kind is the connector kind.
const Kind datasource.Kind = "redshift"

// Option keys.
const (
	OptionApplicationName = postgres.OptionApplicationName
)

// New returns the Redshift connector.
func New() datasource.Connector {
	return postgres.NewVariant(postgres.Variant{
		Info: datasource.Info{
			Kind:        Kind,
			DisplayName: "Amazon Redshift",
			Dialect:     "redshift",
			DefaultPort: 5439,
			Capabilities: datasource.Capabilities{
				Network: true, TLS: true, SSHTunnel: true, ReadOnly: true,
				Cancel: true, Schemas: true, ForeignKeys: true,
			},
			Options: []datasource.Option{
				{Key: OptionApplicationName, Description: "application_name reported to the cluster (default kpivia)"},
			},
		},
		// Redshift rejects these startup parameters. Reads still run in a
		// READ ONLY transaction that is rolled back.
		OmitRuntimeParams: []string{"default_transaction_read_only", "idle_in_transaction_session_timeout"},
		Introspect:        introspect,
		MapType:           mapType,
	})
}

func mapType(ct *sql.ColumnType) sqlexec.ColumnType {
	switch strings.ToUpper(ct.DatabaseTypeName()) {
	case "TIME", "TIMETZ":
		return sqlexec.ColumnType{Type: datasource.TypeTime}
	case "INTERVAL", "INTERVALY2M", "INTERVALD2S", "GEOMETRY", "GEOGRAPHY", "HLLSKETCH":
		return sqlexec.ColumnType{Type: datasource.TypeString}
	}
	return sqlexec.MapColumnType(ct)
}

// columnType maps SVV_COLUMNS.data_type onto logical types.
func columnType(dataType string) datasource.Type {
	name := sqlexec.NormaliseTypeName(dataType)
	switch {
	case strings.HasPrefix(name, "TIMESTAMP"):
		return datasource.TypeTimestamp
	case strings.HasPrefix(name, "TIME"):
		return datasource.TypeTime
	case strings.HasPrefix(name, "INTERVAL"):
		return datasource.TypeString
	case name == "SUPER":
		return datasource.TypeJSON
	}
	if t, ok := sqlexec.TypeByName(name); ok {
		return t
	}
	return datasource.TypeUnknown
}

const tablesSQL = `
SELECT table_schema, table_name, table_type, coalesce(remarks, '')
FROM svv_tables
WHERE table_schema NOT IN ('pg_catalog', 'information_schema', 'pg_internal')
  AND table_schema NOT LIKE 'pg\_temp%'
ORDER BY 1, 2`

const columnsSQL = `
SELECT table_schema, table_name, ordinal_position, column_name, data_type,
       is_nullable = 'YES', coalesce(remarks, '')
FROM svv_columns
WHERE table_schema NOT IN ('pg_catalog', 'information_schema', 'pg_internal')
  AND table_schema NOT LIKE 'pg\_temp%'
ORDER BY 1, 2, 3`

// Redshift's pg_constraint lacks unnest ... WITH ORDINALITY, so constraint
// definitions are read as text and parsed.
const constraintsSQL = `
SELECT n.nspname, c.relname, con.conname, con.contype, pg_get_constraintdef(con.oid)
FROM pg_constraint con
JOIN pg_class c ON c.oid = con.conrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE con.contype IN ('p', 'f')
  AND n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_internal')
ORDER BY 1, 2, 3`

type tableKey struct{ schema, name string }

func introspect(ctx context.Context, db *sql.DB, scope datasource.Scope) (*datasource.Schema, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var tables []datasource.Table
	index := map[tableKey]int{}
	err = each(ctx, tx, tablesSQL, func(rows *sql.Rows) error {
		var t datasource.Table
		var typ string
		if err := rows.Scan(&t.Schema, &t.Name, &typ, &t.Comment); err != nil {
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
	err = each(ctx, tx, columnsSQL, func(rows *sql.Rows) error {
		var (
			k   tableKey
			col datasource.Column
		)
		if err := rows.Scan(&k.schema, &k.name, &col.Position, &col.Name, &col.DatabaseType, &col.Nullable, &col.Comment); err != nil {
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
	err = each(ctx, tx, constraintsSQL, func(rows *sql.Rows) error {
		var (
			k              tableKey
			name, typ, def string
		)
		if err := rows.Scan(&k.schema, &k.name, &name, &typ, &def); err != nil {
			return err
		}
		i, ok := index[k]
		if !ok {
			return nil
		}
		t := &tables[i]
		c, err := parseConstraint(def)
		if err != nil {
			return nil // unparseable definitions are skipped, not fatal
		}
		if typ == "p" {
			t.PrimaryKey = c.columns
			return nil
		}
		if c.refTable == "" {
			return nil
		}
		refSchema := c.refSchema
		if refSchema == "" {
			refSchema = k.schema
		}
		t.ForeignKeys = append(t.ForeignKeys, datasource.ForeignKey{
			Name: name, Columns: c.columns,
			ReferencedSchema: refSchema, ReferencedTable: c.refTable, ReferencedColumns: c.refColumns,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("constraints: %w", err)
	}
	return &datasource.Schema{Tables: tables}, nil
}

func each(ctx context.Context, tx *sql.Tx, query string, fn func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query)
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

type constraint struct {
	columns             []string
	refSchema, refTable string
	refColumns          []string
}

var (
	pkRe = regexp.MustCompile(`(?is)^\s*PRIMARY\s+KEY\s*\((.*)\)\s*$`)
	fkRe = regexp.MustCompile(`(?is)^\s*FOREIGN\s+KEY\s*\((.*?)\)\s*REFERENCES\s+(.+?)\s*\((.*)\)\s*$`)
)

// parseConstraint parses the output of pg_get_constraintdef for primary and
// foreign keys.
func parseConstraint(def string) (constraint, error) {
	if m := pkRe.FindStringSubmatch(def); m != nil {
		cols, err := splitIdents(m[1])
		return constraint{columns: cols}, err
	}
	if m := fkRe.FindStringSubmatch(def); m != nil {
		cols, err := splitIdents(m[1])
		if err != nil {
			return constraint{}, err
		}
		ref, err := splitIdents2(m[2], '.')
		if err != nil || len(ref) == 0 || len(ref) > 2 {
			return constraint{}, fmt.Errorf("bad referenced table in %q", def)
		}
		refCols, err := splitIdents(m[3])
		if err != nil {
			return constraint{}, err
		}
		c := constraint{columns: cols, refTable: ref[len(ref)-1], refColumns: refCols}
		if len(ref) == 2 {
			c.refSchema = ref[0]
		}
		return c, nil
	}
	return constraint{}, fmt.Errorf("unsupported constraint %q", def)
}

func splitIdents(s string) ([]string, error) { return splitIdents2(s, ',') }

// splitIdents2 splits s on sep, honouring double-quoted identifiers, and
// unquotes each part.
func splitIdents2(s string, sep byte) ([]string, error) {
	var (
		out     []string
		cur     strings.Builder
		inQuote bool
	)
	flush := func() {
		out = append(out, strings.TrimSpace(cur.String()))
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '"' && inQuote && i+1 < len(s) && s[i+1] == '"':
			cur.WriteByte('"')
			i++
		case ch == '"':
			inQuote = !inQuote
		case ch == sep && !inQuote:
			flush()
		default:
			cur.WriteByte(ch)
		}
	}
	if inQuote {
		return nil, errors.New("unterminated quoted identifier")
	}
	flush()
	for _, p := range out {
		if p == "" {
			return nil, errors.New("empty identifier")
		}
	}
	return out, nil
}
