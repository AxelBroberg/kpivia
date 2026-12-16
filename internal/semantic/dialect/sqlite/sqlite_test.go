// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sqlite_test

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite" // Pure-Go SQLite driver.

	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/sqlite"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, sqlite.New()) }

type querier struct{ db *sql.DB }

func (q querier) Query(ctx context.Context, query string, args ...any) ([]string, [][]any, error) {
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, err
		}
		out = append(out, vals)
	}
	return cols, out, rows.Err()
}

// TestConformanceLive runs in every test run: SQLite is embedded.
func TestConformanceLive(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	dialecttest.Live(t, sqlite.New(), querier{db})
}
