// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package databricks_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/databricks"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, databricks.New()) }

func TestGolden(t *testing.T) {
	d := databricks.New()
	ts := "`t`.`ts`"
	type result struct {
		sql string
		err error
	}
	r := func(sql string, err error) result { return result{sql, err} }
	cases := []struct {
		got  result
		want string
	}{
		{r(d.QuoteIdent("a`b")), "`a``b`"},
		{r(d.TruncateTime(ts, semantic.TypeTimestamp, semantic.GrainWeek)), "CAST(date_trunc('WEEK', `t`.`ts`) AS TIMESTAMP_NTZ)"},
		{r(d.TruncateTime(ts, semantic.TypeDate, semantic.GrainMonth)), "CAST(date_trunc('MONTH', `t`.`ts`) AS DATE)"},
		{r(d.TruncateTime(ts, semantic.TypeTimestampTZ, semantic.GrainDay)), "CAST(date_trunc('DAY', CAST(`t`.`ts` AS TIMESTAMP_NTZ)) AS TIMESTAMP_NTZ)"},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestampTZ, ":p1")), "CAST(from_utc_timestamp(`t`.`ts`, :p1) AS TIMESTAMP_NTZ)"},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainQuarter, -1)), "CAST(DATEADD(QUARTER, -1, `t`.`ts`) AS DATE)"},
		{r(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainHour, 3)), "CAST(DATEADD(HOUR, 3, `t`.`ts`) AS TIMESTAMP_NTZ)"},
		{r(d.Aggregate(semantic.AggMedian, "`x`")), "MEDIAN(`x`)"},
		{r(d.Cast(":p1", semantic.TypeTimestamp)), "CAST(:p1 AS TIMESTAMP_NTZ)"},
		{r(d.NullSafeEqual("a", "b"), nil), "(a <=> b)"},
		{r(d.ContainsInsensitive("`n`", ":p2"), nil), "(`n` ILIKE :p2)"},
		{r(d.LimitOffset(10, 20), nil), "LIMIT 10 OFFSET 20"},
		{r(d.Placeholder(3), nil), ":p3"},
	}
	for _, c := range cases {
		if c.got.err != nil || c.got.sql != c.want {
			t.Errorf("got %q, %v; want %q", c.got.sql, c.got.err, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	d := databricks.New()
	if _, err := d.QuoteIdent(strings.Repeat("a", 256)); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("256-byte identifier: %v", err)
	}
	if _, err := d.TruncateTime("x", semantic.TypeDate, semantic.GrainHour); err == nil {
		t.Error("date truncated to hour")
	}
}

func FuzzQuoteIdent(f *testing.F) {
	for _, s := range dialecttest.TrickyIdentifiers {
		f.Add(s)
	}
	d := databricks.New()
	f.Fuzz(func(t *testing.T, name string) {
		q, err := d.QuoteIdent(name)
		if err != nil {
			return
		}
		if len(q) < 2 || q[0] != '`' || q[len(q)-1] != '`' {
			t.Fatalf("QuoteIdent(%q) = %q: not delimited", name, q)
		}
		if strings.ReplaceAll(q[1:len(q)-1], "``", "`") != name {
			t.Fatalf("QuoteIdent(%q) = %q: does not round-trip", name, q)
		}
	})
}
