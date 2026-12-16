// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package oracle_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/oracle"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialecttest"
)

func TestConformance(t *testing.T) { dialecttest.Static(t, oracle.New()) }

func TestGolden(t *testing.T) {
	d := oracle.New()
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
		{r(d.TruncateTime(ts, semantic.TypeTimestamp, semantic.GrainWeek)), `CAST(TRUNC("t"."ts", 'IW') AS TIMESTAMP)`},
		{r(d.TruncateTime(ts, semantic.TypeDate, semantic.GrainQuarter)), `TRUNC("t"."ts", 'Q')`},
		{r(d.TruncateTime(ts, semantic.TypeTimestamp, semantic.GrainSecond)), `CAST(CAST("t"."ts" AS DATE) AS TIMESTAMP)`},
		{r(d.TruncateTime(ts, semantic.TypeTimestampTZ, semantic.GrainDay)), `CAST(TRUNC(SYS_EXTRACT_UTC("t"."ts"), 'DD') AS TIMESTAMP)`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestampTZ, ":2")), `CAST((("t"."ts") AT TIME ZONE TO_CHAR(:2)) AS TIMESTAMP)`},
		{r(d.ConvertTimeZone(ts, semantic.TypeTimestamp, ":2")), `CAST(((FROM_TZ(CAST("t"."ts" AS TIMESTAMP), 'UTC')) AT TIME ZONE TO_CHAR(:2)) AS TIMESTAMP)`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainDay, 3)), `("t"."ts" + 3)`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainWeek, -1)), `("t"."ts" + -7)`},
		{r(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainDay, 3)), `("t"."ts" + NUMTODSINTERVAL(3, 'DAY'))`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainHour, 2)), `(CAST("t"."ts" AS TIMESTAMP) + NUMTODSINTERVAL(2, 'HOUR'))`},
		{r(d.AddInterval(ts, semantic.TypeDate, semantic.GrainMonth, 1)),
			`(ADD_MONTHS(TRUNC("t"."ts", 'MM'), 1) + (LEAST(EXTRACT(DAY FROM "t"."ts"), EXTRACT(DAY FROM LAST_DAY(ADD_MONTHS(TRUNC("t"."ts", 'MM'), 1)))) - 1) + ("t"."ts" - TRUNC("t"."ts")))`},
		{r(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainQuarter, -1)),
			`(CAST(ADD_MONTHS(TRUNC("t"."ts", 'MM'), -3) AS TIMESTAMP) + NUMTODSINTERVAL(LEAST(EXTRACT(DAY FROM "t"."ts"), EXTRACT(DAY FROM LAST_DAY(ADD_MONTHS(TRUNC("t"."ts", 'MM'), -3)))) - 1, 'DAY') + ("t"."ts" - TRUNC("t"."ts")))`},
		{r(d.Aggregate(semantic.AggMedian, `"x"`)), `MEDIAN("x")`},
		{r(d.Cast(":1", semantic.TypeString)), `CAST(:1 AS VARCHAR2(4000))`},
		{r(d.Cast(":1", semantic.TypeInteger)), `CAST(:1 AS NUMBER(19))`},
		{r(d.Cast(":1", semantic.TypeTimestampTZ)), `CAST(:1 AS TIMESTAMP WITH TIME ZONE)`},
		{r(d.SafeDivide("a", "b"), nil), `(CAST(a AS BINARY_DOUBLE) / NULLIF(CAST(b AS BINARY_DOUBLE), 0))`},
		{r(d.ContainsInsensitive(`"n"`, ":1"), nil), `(LOWER("n") LIKE LOWER(:1) ESCAPE '\')`},
		{r(d.NullSafeEqual("a", "b"), nil), `(DECODE(a, b, 1, 0) = 1)`},
		{r(d.LimitOffset(10, 20), nil), `OFFSET 20 ROWS FETCH NEXT 10 ROWS ONLY`},
		{r(d.LimitOffset(10, 0), nil), `FETCH NEXT 10 ROWS ONLY`},
		{r(d.LimitOffset(0, 5), nil), `OFFSET 5 ROWS`},
		{r(d.BoolLiteral(true), nil), `1 = 1`},
		{r(d.OrderBy("x", true, semantic.NullsFirst), nil), `x DESC NULLS FIRST`},
		{r(d.Placeholder(3), nil), `:3`},
	}
	for _, c := range cases {
		if c.got.err != nil || c.got.sql != c.want {
			t.Errorf("got %q, %v; want %q", c.got.sql, c.got.err, c.want)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	if got := semantic.EscapeLikeFor(oracle.New(), `a%b_c\d[e]`); got != `a\%b\_c\\d[e]` {
		t.Errorf("EscapeLike = %q", got)
	}
}

func TestErrors(t *testing.T) {
	d := oracle.New()
	if d.Name() != "oracle" || d.Capabilities().AggregateFilter {
		t.Error("unexpected name or capabilities")
	}
	if _, err := d.QuoteIdent(strings.Repeat("a", 129)); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("129-byte identifier: %v", err)
	}
	if _, err := d.QuoteIdent(`a"b`); !errors.Is(err, semantic.ErrInvalidIdentifier) {
		t.Errorf("identifier with a double quote: %v", err)
	}
	if _, err := d.TruncateTime("x", semantic.TypeDate, semantic.GrainHour); err == nil {
		t.Error("date truncated to hour")
	}
	if _, err := d.Cast("x", semantic.TypeUnknown); err == nil {
		t.Error("cast to unknown succeeded")
	}
}

func FuzzQuoteIdent(f *testing.F) {
	for _, s := range dialecttest.TrickyIdentifiers {
		f.Add(s)
	}
	d := oracle.New()
	f.Fuzz(func(t *testing.T, name string) {
		q, err := d.QuoteIdent(name)
		if err != nil {
			return
		}
		if len(q) < 2 || q[0] != '"' || q[len(q)-1] != '"' || q[1:len(q)-1] != name {
			t.Fatalf("QuoteIdent(%q) = %q: not a plain quoted identifier", name, q)
		}
		if strings.Contains(name, `"`) {
			t.Fatalf("QuoteIdent(%q) accepted a double quote", name)
		}
	})
}
