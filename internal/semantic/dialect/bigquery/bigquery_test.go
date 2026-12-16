// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package bigquery_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/bigquery"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, bigquery.New()) }

func TestGolden(t *testing.T) {
	d := bigquery.New()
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
		{r(d.QuoteIdent("a`b\\c")), "`a\\`b\\\\c`"},
		{r(d.TruncateTime(ts, semantic.TypeTimestamp, semantic.GrainWeek)), "DATETIME_TRUNC(`t`.`ts`, WEEK(MONDAY))"},
		{r(d.TruncateTime(ts, semantic.TypeDate, semantic.GrainQuarter)), "DATE_TRUNC(`t`.`ts`, QUARTER)"},
		{r(d.TruncateTime(ts, semantic.TypeTimestampTZ, semantic.GrainDay)), "DATETIME_TRUNC(DATETIME(`t`.`ts`, 'UTC'), DAY)"},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestampTZ, "?")), "DATETIME(`t`.`ts`, ?)"},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestamp, "?")), "DATETIME(TIMESTAMP(`t`.`ts`, 'UTC'), ?)"},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainMonth, -1)), "DATE_ADD(`t`.`ts`, INTERVAL -1 MONTH)"},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainHour, 2)), "DATETIME_ADD(CAST(`t`.`ts` AS DATETIME), INTERVAL 2 HOUR)"},
		{r(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainQuarter, 1)), "DATETIME_ADD(`t`.`ts`, INTERVAL 1 QUARTER)"},
		{r(d.Cast("?", semantic.TypeTimestamp)), "CAST(? AS DATETIME)"},
		{r(d.Cast("?", semantic.TypeJSON)), "PARSE_JSON(CAST(? AS STRING))"},
		{r(d.SafeDivide("a", "b"), nil), "SAFE_DIVIDE(CAST(a AS FLOAT64), CAST(b AS FLOAT64))"},
		{r(d.ContainsInsensitive("`n`", "?"), nil), "(LOWER(`n`) LIKE LOWER(?))"},
		{r(d.LimitOffset(10, 20), nil), "LIMIT 10 OFFSET 20"},
		{r(d.Placeholder(3), nil), "?"},
	}
	for _, c := range cases {
		if c.got.err != nil || c.got.sql != c.want {
			t.Errorf("got %q, %v; want %q", c.got.sql, c.got.err, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	d := bigquery.New()
	if _, err := d.QuoteIdent(strings.Repeat("a", 301)); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("301-byte identifier: %v", err)
	}
	if _, err := d.Aggregate(semantic.AggMedian, "x"); err == nil {
		t.Error("median should be unsupported")
	}
	if _, err := d.TruncateTime("x", semantic.TypeDate, semantic.GrainHour); err == nil {
		t.Error("date truncated to hour")
	}
}

// FuzzQuoteIdent checks that a quoted identifier is one well-formed
// backtick-delimited name: the payload can never close the quotes early.
func FuzzQuoteIdent(f *testing.F) {
	for _, s := range dialecttest.TrickyIdentifiers {
		f.Add(s)
	}
	d := bigquery.New()
	f.Fuzz(func(t *testing.T, name string) {
		q, err := d.QuoteIdent(name)
		if err != nil {
			return
		}
		if len(q) < 2 || q[0] != '`' || q[len(q)-1] != '`' {
			t.Fatalf("QuoteIdent(%q) = %q: not delimited", name, q)
		}
		var got []byte
		inner := q[1 : len(q)-1]
		for i := 0; i < len(inner); i++ {
			switch {
			case inner[i] == '\\' && i+1 < len(inner):
				i++
				got = append(got, inner[i])
			case inner[i] == '`' || inner[i] == '\\':
				t.Fatalf("QuoteIdent(%q) = %q: unescaped delimiter", name, q)
			default:
				got = append(got, inner[i])
			}
		}
		if string(got) != name {
			t.Fatalf("QuoteIdent(%q) = %q: does not round-trip", name, q)
		}
	})
}
