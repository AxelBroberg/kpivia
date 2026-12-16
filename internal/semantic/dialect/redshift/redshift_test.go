// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package redshift_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/redshift"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, redshift.New()) }

func TestGolden(t *testing.T) {
	d := redshift.New()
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
		{r(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainQuarter, -1)), `DATEADD(month, -3, "t"."ts")`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainWeek, 2)), `CAST(DATEADD(day, 14, "t"."ts") AS date)`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainHour, 2)), `DATEADD(hour, 2, "t"."ts")`},
		{r(d.Aggregate(semantic.AggMedian, `"x"`)), `MEDIAN("x")`},
		{r(d.Aggregate(semantic.AggSum, `"x"`)), `SUM("x")`},
		{r(d.Cast("$1", semantic.TypeString)), `CAST($1 AS varchar(max))`},
		{r(d.Cast("$1", semantic.TypeDecimal)), `CAST($1 AS numeric(38,10))`},
		{r(d.Cast("$1", semantic.TypeJSON)), `JSON_PARSE(CAST($1 AS varchar(max)))`},
		{r(d.NullSafeEqual("a", "b"), nil), `(a = b OR (a IS NULL AND b IS NULL))`},
		{r(d.Placeholder(3), nil), `$3`},
	}
	for _, c := range cases {
		if c.got.err != nil || c.got.sql != c.want {
			t.Errorf("got %q, %v; want %q", c.got.sql, c.got.err, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	d := redshift.New()
	if d.Name() != "redshift" || d.Capabilities().AggregateFilter {
		t.Error("unexpected name or capabilities")
	}
	if _, err := d.QuoteIdent(strings.Repeat("a", 128)); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("128-byte identifier: %v", err)
	}
	if q, err := d.QuoteIdent(`a"b`); err != nil || q != `"a""b"` {
		t.Errorf("QuoteIdent = %q, %v", q, err)
	}
	if _, err := d.Cast("x", semantic.TypeUnknown); err == nil {
		t.Error("Cast to unknown succeeded")
	}
}

func FuzzQuoteIdent(f *testing.F) {
	for _, s := range dialecttest.TrickyIdentifiers {
		f.Add(s)
	}
	d := redshift.New()
	f.Fuzz(func(t *testing.T, name string) {
		q, err := d.QuoteIdent(name)
		if err != nil {
			return
		}
		if len(q) < 2 || q[0] != '"' || q[len(q)-1] != '"' {
			t.Fatalf("QuoteIdent(%q) = %q: not delimited", name, q)
		}
		if strings.ReplaceAll(q[1:len(q)-1], `""`, `"`) != name {
			t.Fatalf("QuoteIdent(%q) = %q: does not round-trip", name, q)
		}
	})
}
