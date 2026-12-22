// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

const shopSchema = `
CREATE SCHEMA shop;
CREATE TABLE shop.customers (id int PRIMARY KEY, name text, email text, country text, created_on date);
CREATE TABLE shop.orders (id int PRIMARY KEY, customer_id int, status text, amount numeric, ordered_at timestamptz);
CREATE TABLE shop.order_items (id int PRIMARY KEY, order_id int, product text, quantity int);

INSERT INTO shop.customers VALUES
  (1, 'Astrid', 'a@example.com', 'SE', '2023-05-01'),
  (2, 'Bjørn 100% Pure', 'b@example.com', 'NO', '2023-06-01'),
  (3, 'Carla', 'c@example.com', 'IT', '2024-01-10'),
  (4, 'Dana', 'd@example.com', NULL, '2024-02-01');

-- Order 10 has two items (fan-out); order 13 has none.
INSERT INTO shop.orders VALUES
  (10, 1, 'completed', 100, '2024-01-15 10:00:00+00'),
  (11, 1, 'completed', 50,  '2024-01-31 23:30:00+00'),   -- February in Stockholm
  (12, 2, 'cancelled', 200, '2024-02-10 08:00:00+00'),
  (13, 3, 'completed', 30,  '2024-03-01 12:00:00+00'),
  (14, 4, NULL,        70,  '2025-01-01 00:00:00+00');

INSERT INTO shop.order_items VALUES
  (100, 10, 'apple', 2),
  (101, 10, 'pear',  1),
  (102, 11, 'apple', 5),
  (103, 12, 'pear',  4),
  (104, 14, 'apple', 1);
`

// liveWant are the expected rows per compile case, rendered with
// dialecttest.Normalise and joined with "|".
var liveWant = map[string][]string{
	"revenue_by_status":         {"cancelled|200|1", "completed|180|3", "NULL|70|1"},
	"totals_only":               {"450|5|90|200|4"},
	"dimension_only":            {"IT", "NO", "SE", "NULL"},
	"monthly_stockholm":         {"2024-01-01 00:00:00|1", "2024-02-01 00:00:00|2", "2024-03-01 00:00:00|1", "2025-01-01 00:00:00|1"},
	"monthly_utc":               {"2024-01-01 00:00:00|2", "2024-02-01 00:00:00|1", "2024-03-01 00:00:00|1", "2025-01-01 00:00:00|1"},
	"revenue_by_product_fanout": {"apple|220|3|2", "pear|300|2|1", "NULL|30|1|1"},
	// Astrid has two completed orders but counts once.
	"customers_by_status_fanout":      {"cancelled|1", "completed|2", "NULL|1"},
	"multi_model_by_country":          {"IT|30|NULL|1", "NO|200|4|1", "SE|150|8|1", "NULL|70|1|1"},
	"measure_filters":                 {"IT|30|30", "NO|NULL|200", "SE|150|150", "NULL|NULL|70"},
	"filters":                         {"0"},
	"segment_and_having":              {"Astrid|150"},
	"measure_as_dimension":            {"100|1", "200|1"},
	"expression_dimension":            {"true|2"},
	"distinct_dimensions":             {"IT", "NO", "SE", "NULL"},
	"or_group":                        {"3"},
	"nested_groups_with_flat_filters": {"350"},
	"or_group_on_measures":            {"IT|30", "NO|200", "SE|150"},
	"and_group_rows_and_measures":     {"NO|200", "SE|150"},
	"ends_with_not_between":           {"2"},
	"ratio_metrics":                   {"IT|30|30", "NO|200|200", "SE|75|150", "NULL|70|70"},
	"derived_metrics":                 {"358.5|180"},
	"cumulative_monthly":              {"2024-01-01 00:00:00|150|150", "2024-02-01 00:00:00|200|350", "2024-03-01 00:00:00|30|380", "2025-01-01 00:00:00|70|450"},
	"cumulative_partitioned":          {"completed|2024-01-01 00:00:00|150", "cancelled|2024-02-01 00:00:00|200", "completed|2024-03-01 00:00:00|180", "NULL|2025-01-01 00:00:00|70"},
	"month_over_month":                {"2024-01-01 00:00:00|150|NULL", "2024-02-01 00:00:00|200|0.33333333333333326", "2024-03-01 00:00:00|30|-0.85", "2025-01-01 00:00:00|70|NULL"},
	"year_over_year_filtered":         {"2025-01-01 00:00:00|70|380|-310"},
}

func TestCompileLive(t *testing.T) {
	db := pgtest.New(t)
	if _, err := db.Pool.Exec(t.Context(), shopSchema); err != nil {
		t.Fatal(err)
	}
	p := compileFixture(t)
	q := pgQuerier{db}
	for name, query := range compileCases {
		t.Run(name, func(t *testing.T) {
			c, err := semantic.Compile(p, postgres.New(), query, semantic.CompileOptions{})
			if err != nil {
				t.Fatal(err)
			}
			cols, rows, err := q.Query(t.Context(), c.SQL, c.Args...)
			if err != nil {
				t.Fatalf("%v\n%s", err, c.SQL)
			}
			if len(cols) != len(c.Columns) {
				t.Fatalf("%d columns, metadata has %d", len(cols), len(c.Columns))
			}
			for i, col := range cols {
				if col != c.Columns[i].Name {
					t.Errorf("column %d = %q, metadata %q", i, col, c.Columns[i].Name)
				}
			}
			got := make([]string, len(rows))
			for i, r := range rows {
				vals := make([]string, len(r))
				for j, v := range r {
					vals[j] = dialecttest.Normalise(v)
				}
				got[i] = strings.Join(vals, "|")
			}
			if fmt.Sprint(got) != fmt.Sprint(liveWant[name]) {
				t.Errorf("rows = %q, want %q\nSQL: %s\nargs: %v", got, liveWant[name], c.SQL, c.Args)
			}
		})
	}
}

// TestCompileLiveFilters checks filter semantics against real data.
func TestCompileLiveFilters(t *testing.T) {
	db := pgtest.New(t)
	if _, err := db.Pool.Exec(t.Context(), shopSchema); err != nil {
		t.Fatal(err)
	}
	p := compileFixture(t)
	count := func(fs ...*semantic.QueryFilter) string {
		t.Helper()
		c, err := semantic.Compile(p, postgres.New(), &semantic.Query{Measures: []string{"orders.order_count"}, Filters: fs}, semantic.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, rows, err := pgQuerier{db}.Query(t.Context(), c.SQL, c.Args...)
		if err != nil {
			t.Fatalf("%v\n%s", err, c.SQL)
		}
		return dialecttest.Normalise(rows[0][0])
	}
	f := func(field string, op semantic.FilterOp, vals ...any) *semantic.QueryFilter {
		return &semantic.QueryFilter{Field: field, Op: op, Values: vals}
	}
	cases := []struct {
		f    *semantic.QueryFilter
		want string
	}{
		{f("orders.status", semantic.OpEq, "completed"), "3"},
		{f("orders.status", semantic.OpNeq, "completed"), "2"}, // includes NULL
		{f("orders.status", semantic.OpIn, "completed", "cancelled"), "4"},
		{f("orders.status", semantic.OpNotIn, "completed"), "2"},
		{f("orders.status", semantic.OpIsNull), "1"},
		{f("orders.status", semantic.OpNotNull), "4"},
		{f("orders.amount", semantic.OpGt, 70), "2"},
		{f("orders.amount", semantic.OpGte, 70), "3"},
		{f("orders.amount", semantic.OpLt, 50), "1"},
		{f("orders.amount", semantic.OpLte, 50.0), "2"},
		{f("orders.amount", semantic.OpBetween, 50, 100), "3"},
		{f("orders.ordered_at", semantic.OpGte, "2024-02-01"), "3"},
		{f("orders.ordered_at", semantic.OpLt, "2024-02-01T00:00:00+01:00"), "1"}, // 23:00 UTC on Jan 31 excludes order 11 (23:30 UTC)
		{f("customers.name", semantic.OpContains, "100%"), "1"},
		{f("customers.name", semantic.OpContains, "1_0"), "0"},
		{f("customers.name", semantic.OpStartsWith, "ast"), "2"},
		{f("customers.name", semantic.OpEndsWith, "Pure"), "1"},
		{f("customers.name", semantic.OpEndsWith, "00% Pure"), "1"},
		{f("customers.name", semantic.OpEndsWith, "0_ Pure"), "0"}, // _ is not a wildcard
		{f("customers.name", semantic.OpEndsWith, "%"), "0"},       // nor is %
		{f("customers.name", semantic.OpEndsWith, "RID"), "2"},     // case-insensitive, like starts_with
		{f("orders.amount", semantic.OpNotBetween, 50, 100), "2"},
		{f("orders.status", semantic.OpNotBetween, "b", "d"), "1"}, // NULL status is outside any range
		{f("customers.name", semantic.OpNotContains, "a"), "1"},    // Bjørn 100% Pure
		{f("customers.country", semantic.OpEq, "'; DROP TABLE shop.orders; --"), "0"},
		{f("customers.signup_date", semantic.OpGte, "2024-01-01"), "2"},
		{f("orders.big", semantic.OpEq, false), "3"},
	}
	for _, c := range cases {
		if got := count(c.f); got != c.want {
			t.Errorf("%s %s %v: %s rows, want %s", c.f.Field, c.f.Op, c.f.Values, got, c.want)
		}
	}
	if got := count(); got != "5" {
		t.Errorf("table was modified: %s orders", got)
	}
}

type pgQuerier struct{ db *pgtest.DB }

func (q pgQuerier) Query(ctx context.Context, sql string, args ...any) ([]string, [][]any, error) {
	rows, err := q.db.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var cols []string
	for _, fd := range rows.FieldDescriptions() {
		cols = append(cols, fd.Name)
	}
	var out [][]any
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			return nil, nil, err
		}
		out = append(out, v)
	}
	return cols, out, rows.Err()
}
