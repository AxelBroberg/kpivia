// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package postgres_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, postgres.New()) }

func TestQuoteIdent(t *testing.T) {
	d := postgres.New()
	cases := map[string]string{
		"orders":   `"orders"`,
		"Orders":   `"Orders"`,
		`a"b`:      `"a""b"`,
		`""`:       `""""""`,
		"with sp":  `"with sp"`,
		"ünïcødé":  `"ünïcødé"`,
		`x"; --`:   `"x""; --"`,
		"a`b[c]'d": "\"a`b[c]'d\"",
	}
	for in, want := range cases {
		got, err := d.QuoteIdent(in)
		if err != nil || got != want {
			t.Errorf("QuoteIdent(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	q, err := semantic.QuoteQualified(d, "sales", `or"ders`)
	if err != nil || q != `"sales"."or""ders"` {
		t.Errorf("QuoteQualified = %q, %v", q, err)
	}
}

func TestGolden(t *testing.T) {
	d := postgres.New()
	ts := `"t"."ts"`
	type result struct {
		sql string
		err error
	}
	r := func(sql string, err error) result { return result{sql, err} }
	cases := []struct {
		got  result
		want string
	}{
		{r(d.TruncateTime(ts, semantic.TypeTimestamp, semantic.GrainWeek)), `date_trunc('week', "t"."ts")`},
		{r(d.TruncateTime(ts, semantic.TypeDate, semantic.GrainQuarter)), `CAST(date_trunc('quarter', "t"."ts") AS date)`},
		{r(d.TruncateTime(ts, semantic.TypeTimestampTZ, semantic.GrainDay)), `date_trunc('day', "t"."ts" AT TIME ZONE 'UTC')`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestampTZ, "$1")), `("t"."ts" AT TIME ZONE $1)`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestamp, "$2")), `(("t"."ts" AT TIME ZONE 'UTC') AT TIME ZONE $2)`},
		{r(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainQuarter, -1)), `("t"."ts" + -3 * INTERVAL '1 month')`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainWeek, 2)), `CAST(("t"."ts" + 14 * INTERVAL '1 day') AS date)`},
		{r(d.Aggregate(semantic.AggCount, "")), `COUNT(*)`},
		{r(d.Aggregate(semantic.AggCountDistinct, `"id"`)), `COUNT(DISTINCT "id")`},
		{r(d.Aggregate(semantic.AggMedian, `"x"`)), `percentile_cont(0.5) WITHIN GROUP (ORDER BY "x")`},
		{r(d.Cast("$1", semantic.TypeFloat)), `CAST($1 AS double precision)`},
		{r(d.SafeDivide(`"a"`, `"b"`), nil), `(CAST("a" AS double precision) / NULLIF(CAST("b" AS double precision), 0))`},
		{r(d.ContainsInsensitive(`"name"`, "$3"), nil), `("name" ILIKE $3 ESCAPE '\')`},
		{r(d.OrderBy(`"x"`, true, semantic.NullsFirst), nil), `"x" DESC NULLS FIRST`},
		{r(d.OrderBy(`"x"`, false, semantic.NullsLast), nil), `"x" ASC NULLS LAST`},
		{r(d.LimitOffset(100, 0), nil), `LIMIT 100`},
		{r(d.LimitOffset(0, 5), nil), `OFFSET 5`},
		{r(d.LimitOffset(10, 20), nil), `LIMIT 10 OFFSET 20`},
		{r(d.Placeholder(12), nil), `$12`},
	}
	for _, c := range cases {
		if c.got.err != nil || c.got.sql != c.want {
			t.Errorf("got %q, %v; want %q", c.got.sql, c.got.err, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	d := postgres.New()
	if _, err := d.QuoteIdent(strings.Repeat("a", 64)); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("64-byte identifier: %v", err)
	}
	if _, err := d.Cast("x", semantic.TypeUnknown); err == nil {
		t.Error("Cast to unknown succeeded")
	}
}

// FuzzQuoteIdent checks that a quoted identifier is always a single,
// well-formed PostgreSQL delimited identifier: the payload can never close
// the quotes early and inject SQL.
func FuzzQuoteIdent(f *testing.F) {
	for _, s := range dialecttest.TrickyIdentifiers {
		f.Add(s)
	}
	d := postgres.New()
	f.Fuzz(func(t *testing.T, name string) {
		q, err := d.QuoteIdent(name)
		if err != nil {
			return
		}
		if len(q) < 2 || q[0] != '"' || q[len(q)-1] != '"' {
			t.Fatalf("QuoteIdent(%q) = %q: not delimited", name, q)
		}
		inner := q[1 : len(q)-1]
		if strings.ReplaceAll(strings.ReplaceAll(inner, `""`, ""), `"`, "X") != strings.ReplaceAll(inner, `""`, "") {
			t.Fatalf("QuoteIdent(%q) = %q: unescaped quote", name, q)
		}
		if strings.ReplaceAll(inner, `""`, `"`) != name {
			t.Fatalf("QuoteIdent(%q) = %q: does not round-trip", name, q)
		}
	})
}
