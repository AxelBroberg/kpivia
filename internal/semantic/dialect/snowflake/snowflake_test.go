// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package snowflake_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/snowflake"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, snowflake.New()) }

func TestGolden(t *testing.T) {
	d := snowflake.New()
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
		{r(d.TruncateTime(ts, semantic.TypeTimestamp, semantic.GrainWeek)), `DATE_TRUNC('week', "t"."ts")`},
		{r(d.TruncateTime(ts, semantic.TypeDate, semantic.GrainQuarter)), `CAST(DATE_TRUNC('quarter', "t"."ts") AS DATE)`},
		{r(d.TruncateTime(ts, semantic.TypeTimestampTZ, semantic.GrainDay)), `DATE_TRUNC('day', CAST(CONVERT_TIMEZONE('UTC', "t"."ts") AS TIMESTAMP_NTZ))`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestampTZ, "?")), `CAST(CONVERT_TIMEZONE(?, "t"."ts") AS TIMESTAMP_NTZ)`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestamp, "?")), `CONVERT_TIMEZONE('UTC', ?, "t"."ts")`},
		{r(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainQuarter, -1)), `DATEADD(quarter, -1, "t"."ts")`},
		{r(d.Aggregate(semantic.AggMedian, `"x"`)), `MEDIAN("x")`},
		{r(d.Cast("?", semantic.TypeJSON)), `PARSE_JSON(CAST(? AS VARCHAR))`},
		{r(d.Cast("?", semantic.TypeInteger)), `CAST(? AS NUMBER(38,0))`},
		{r(d.NullSafeEqual("a", "b"), nil), `EQUAL_NULL(a, b)`},
		{r(d.ContainsInsensitive(`"n"`, "?"), nil), `("n" ILIKE ? ESCAPE '\\')`},
		{r(d.Placeholder(7), nil), `?`},
		{r(d.LimitOffset(10, 20), nil), `LIMIT 10 OFFSET 20`},
	}
	for _, c := range cases {
		if c.got.err != nil || c.got.sql != c.want {
			t.Errorf("got %q, %v; want %q", c.got.sql, c.got.err, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	d := snowflake.New()
	if d.Name() != "snowflake" || d.Capabilities().AggregateFilter {
		t.Error("unexpected name or capabilities")
	}
	if _, err := d.QuoteIdent(strings.Repeat("a", 256)); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("256-byte identifier: %v", err)
	}
	if _, err := d.Cast("x", semantic.TypeUnknown); err == nil {
		t.Error("Cast to unknown succeeded")
	}
}

func FuzzQuoteIdent(f *testing.F) {
	for _, s := range dialecttest.TrickyIdentifiers {
		f.Add(s)
	}
	d := snowflake.New()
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
