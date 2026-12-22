// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build cgo

package uploads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/duckdb/duckdb-go/v2"
)

const available = true

// sandbox opens a DuckDB database (path, or in memory when empty) that can
// read only files in staging, with extensions and configuration locked.
// It returns a single connection; close both when done.
func sandbox(ctx context.Context, path, staging, memoryLimit string) (*sql.Conn, func(), error) {
	q := url.Values{}
	q.Set("autoinstall_known_extensions", "false")
	q.Set("autoload_known_extensions", "false")
	q.Set("allow_community_extensions", "false")
	q.Set("allow_unsigned_extensions", "false")
	q.Set("memory_limit", memoryLimit)
	q.Set("threads", "4")
	c, err := duckdb.NewConnector(path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("open duckdb: %w", err)
	}
	db := sql.OpenDB(c)
	closeAll := func() { _ = db.Close(); _ = c.Close() }
	conn, err := db.Conn(ctx)
	if err != nil {
		closeAll()
		return nil, nil, err
	}
	for _, stmt := range []string{
		"SET allowed_directories = [" + quote(staging) + "]",
		"SET enable_external_access = false",
		"SET lock_configuration = true",
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			_ = conn.Close()
			closeAll()
			return nil, nil, fmt.Errorf("configure duckdb: %w", err)
		}
	}
	return conn, func() { _ = conn.Close(); closeAll() }, nil
}

// fileError makes DuckDB's complaints about the file readable for clients.
func fileError(err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	msg := err.Error()
	if i := strings.Index(msg, "\n"); i > 0 {
		msg = msg[:i]
	}
	return fmt.Errorf("%w: the file could not be read: %s", ErrInvalid, msg)
}

func preview(ctx context.Context, st *Staged, memoryLimit string) (*Preview, error) {
	c, done, err := sandbox(ctx, "", st.stagingDir(), memoryLimit)
	if err != nil {
		return nil, err
	}
	defer done()
	p := &Preview{Format: st.Format}
	from, columns, err := detect(ctx, c, st)
	if err != nil {
		return nil, err
	}
	p.Columns = columns
	rows, err := c.QueryContext(ctx, fmt.Sprintf("SELECT COLUMNS(*)::VARCHAR FROM %s LIMIT %d", from, PreviewRows))
	if err != nil {
		return nil, fileError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		vals := make([]sql.NullString, len(p.Columns))
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]*string, len(vals))
		for i, v := range vals {
			if v.Valid {
				s := v.String
				row[i] = &s
			}
		}
		p.Rows = append(p.Rows, row)
	}
	return p, fileError(rows.Err())
}

// detect returns the table function to read st with and the columns it
// yields. A CSV file separated by semicolons or tabs may write decimals with
// a comma ("1200,50"), which DuckDB does not detect: it is read that way
// when this turns text columns into numbers without losing any.
func detect(ctx context.Context, c *sql.Conn, st *Staged) (string, []Column, error) {
	from := reader(st)
	columns, err := describe(ctx, c, from)
	if err != nil || st.Format == FormatParquet {
		return from, columns, err
	}
	var delim string
	// The path is the server-generated staging path; no client input.
	sniff := "SELECT Delimiter FROM sniff_csv(" + quote(st.path) + ", sample_size = 20480)" // #nosec G202
	if err := c.QueryRowContext(ctx, sniff).Scan(&delim); err != nil {
		return "", nil, fileError(err)
	}
	if delim != ";" && delim != "\t" {
		return from, columns, nil
	}
	comma := commaReader(st)
	other, err := describe(ctx, c, comma)
	if err != nil || !moreNumbers(columns, other) {
		// A file that cannot be read with decimal commas keeps the default.
		return from, columns, ctx.Err()
	}
	return comma, other, nil
}

func describe(ctx context.Context, c *sql.Conn, from string) ([]Column, error) {
	// from quotes the server-generated staging path; no client input.
	rows, err := c.QueryContext(ctx, "DESCRIBE SELECT * FROM "+from) // #nosec G202
	if err != nil {
		return nil, fileError(err)
	}
	defer func() { _ = rows.Close() }()
	var columns []Column
	for rows.Next() {
		var name, typ string
		var null, key, def, extra sql.NullString
		if err := rows.Scan(&name, &typ, &null, &key, &def, &extra); err != nil {
			return nil, err
		}
		columns = append(columns, Column{Name: name, Type: typ})
	}
	return columns, fileError(rows.Err())
}

func numeric(typ string) bool {
	return typ == "BIGINT" || typ == "HUGEINT" || typ == "DOUBLE" || strings.HasPrefix(typ, "DECIMAL")
}

// moreNumbers reports whether b keeps every numeric column of a and has at
// least one more.
func moreNumbers(a, b []Column) bool {
	if len(a) != len(b) {
		return false
	}
	more := false
	for i := range a {
		was, is := numeric(a[i].Type), numeric(b[i].Type)
		if was && !is {
			return false
		}
		more = more || is && !was
	}
	return more
}

func tableExists(ctx context.Context, c *sql.Conn, table string) (bool, error) {
	var n int
	err := c.QueryRowContext(ctx,
		"SELECT count(*) FROM duckdb_tables() WHERE database_name = current_database() AND schema_name = 'main' AND table_name = ?",
		table).Scan(&n)
	return n > 0, err
}

func load(ctx context.Context, path string, st *Staged, in LoadInput, memoryLimit string) (int64, error) {
	// Identifiers cannot be bound as parameters, so only a plain name
	// (checked again here, whatever the caller did) ever reaches the SQL.
	if !tableName.MatchString(in.Table) {
		return 0, fmt.Errorf("%w: table name %q", ErrInvalid, in.Table)
	}
	c, done, err := sandbox(ctx, path, st.stagingDir(), memoryLimit)
	if err != nil {
		return 0, err
	}
	defer done()
	exists, err := tableExists(ctx, c, in.Table)
	if err != nil {
		return 0, err
	}
	from, _, err := detect(ctx, c, st)
	if err != nil {
		return 0, err
	}
	var stmt string
	switch {
	case in.Mode == ModeCreate && exists:
		return 0, fmt.Errorf("%w: %s; choose replace or append", ErrExists, in.Table)
	case in.Mode == ModeAppend && !exists:
		return 0, fmt.Errorf("%w: %s; create it first", ErrNotFound, in.Table)
	case in.Mode == ModeAppend:
		stmt = "INSERT INTO " + ident(in.Table) + " BY NAME SELECT * FROM " + from
	default:
		stmt = "CREATE OR REPLACE TABLE " + ident(in.Table) + " AS SELECT * FROM " + from
	}
	if _, err := c.ExecContext(ctx, stmt); err != nil {
		return 0, fileError(err)
	}
	var n int64
	if err := c.QueryRowContext(ctx, "SELECT count(*) FROM "+ident(in.Table)).Scan(&n); err != nil {
		return 0, err
	}
	if _, err := c.ExecContext(ctx, "CHECKPOINT"); err != nil {
		return 0, err
	}
	return n, nil
}

func drop(ctx context.Context, path, table, memoryLimit string) error {
	// Nothing is read from outside the database; the staging directory
	// is only the sandbox's allowed directory.
	c, done, err := sandbox(ctx, path, path+".none", memoryLimit)
	if err != nil {
		return err
	}
	defer done()
	exists, err := tableExists(ctx, c, table)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if _, err := c.ExecContext(ctx, "DROP TABLE "+ident(table)); err != nil {
		return err
	}
	_, err = c.ExecContext(ctx, "CHECKPOINT")
	return err
}
