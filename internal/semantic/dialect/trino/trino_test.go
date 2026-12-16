// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package trino_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/trino"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, trino.New()) }

func TestGolden(t *testing.T) {
	d := trino.New()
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
		{r(d.TruncateTime(ts, semantic.TypeTimestampTZ, semantic.GrainDay)), `date_trunc('day', CAST(at_timezone("t"."ts", 'UTC') AS timestamp(6)))`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestampTZ, "?")), `CAST(at_timezone("t"."ts", ?) AS timestamp(6))`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestamp, "?")), `CAST(at_timezone(with_timezone("t"."ts", 'UTC'), ?) AS timestamp(6))`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainMonth, -2)), `date_add('month', -2, "t"."ts")`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainHour, 2)), `date_add('hour', 2, CAST("t"."ts" AS timestamp(6)))`},
		{r(d.Cast("?", semantic.TypeTimestampTZ)), `CAST(? AS timestamp(6) with time zone)`},
		{r(d.Cast("?", semantic.TypeJSON)), `json_parse(CAST(? AS varchar))`},
		{r(d.ContainsInsensitive(`"n"`, "?"), nil), `(lower("n") LIKE lower(?) ESCAPE '\')`},
		{r(d.LimitOffset(10, 20), nil), `OFFSET 20 LIMIT 10`},
		{r(d.LimitOffset(10, 0), nil), `LIMIT 10`},
		{r(d.LimitOffset(0, 5), nil), `OFFSET 5`},
		{r(d.Placeholder(2), nil), `?`},
	}
	for _, c := range cases {
		if c.got.err != nil || c.got.sql != c.want {
			t.Errorf("got %q, %v; want %q", c.got.sql, c.got.err, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	d := trino.New()
	if _, err := d.QuoteIdent(strings.Repeat("a", 129)); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("129-byte identifier: %v", err)
	}
	if _, err := d.Aggregate(semantic.AggMedian, "x"); err == nil {
		t.Error("median should be unsupported")
	}
	if _, err := d.TruncateTime("x", semantic.TypeDate, semantic.GrainHour); err == nil {
		t.Error("date truncated to hour")
	}
}

func FuzzQuoteIdent(f *testing.F) {
	for _, s := range dialecttest.TrickyIdentifiers {
		f.Add(s)
	}
	d := trino.New()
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
