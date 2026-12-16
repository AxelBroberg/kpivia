// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package dialecttest is the conformance suite for semantic.Dialect
// implementations. Every dialect runs [Static] in its unit tests and [Live]
// in its integration tests against a real database:
//
//	func TestConformance(t *testing.T) { dialecttest.Static(t, mydialect.New()) }
//
//	func TestConformanceLive(t *testing.T) {
//		db := startDatabase(t) // e.g. a Testcontainer
//		dialecttest.Live(t, mydialect.New(), querier{db})
//	}
//
// Live checks behaviour that string comparisons cannot: identifier quoting
// round trips, ISO week starts, month-end clamping, time zone conversion,
// NULL ordering and division by zero.
package dialecttest

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Querier runs one statement with bound arguments and returns its column
// names and rows. Connectors adapt their connection to it in tests.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (columns []string, rows [][]any, err error)
}

// TrickyIdentifiers are valid identifiers that break naive quoting. Every
// dialect must quote them so they round-trip unchanged.
var TrickyIdentifiers = []string{
	`plain`,
	`MixedCase`,
	`with space`,
	`a"b`,
	"a`b",
	`a]b`,
	`a[b`,
	`a'b`,
	`a\b`,
	`select`,
	`x"; DROP TABLE t; --`,
	"x`; DROP TABLE t; --",
	`x]; DROP TABLE t; --`,
	`ünïcødé`,
	`日本`,
	`$1`,
	`?`,
	`@p1`,
	`--`,
	`/*`,
}

// unrepresentable lists, per dialect name, identifiers from
// TrickyIdentifiers that the engine cannot represent at all. QuoteIdent must
// reject them with ErrInvalidIdentifier instead of quoting them. Oracle
// identifiers cannot contain a double quote.
var unrepresentable = map[string][]string{
	"oracle": {`a"b`, `x"; DROP TABLE t; --`},
}

// quotable returns the identifiers d must quote and round-trip.
func quotable(d semantic.Dialect) []string {
	skip := unrepresentable[d.Name()]
	var out []string
	for _, n := range TrickyIdentifiers {
		if !slices.Contains(skip, n) {
			out = append(out, n)
		}
	}
	return append(out, strings.Repeat("x", d.Capabilities().MaxIdentifierLength))
}

// Static checks a dialect without a database.
func Static(t *testing.T, d semantic.Dialect) {
	t.Helper()
	t.Run("Name", func(t *testing.T) {
		n := d.Name()
		if n == "" || n != strings.ToLower(n) || strings.ContainsAny(n, " \t\n") {
			t.Errorf("Name() = %q, want a non-empty lower-case token", n)
		}
	})
	caps := d.Capabilities()
	t.Run("Capabilities", func(t *testing.T) {
		if caps.MaxIdentifierLength <= 0 {
			t.Errorf("MaxIdentifierLength = %d, want > 0", caps.MaxIdentifierLength)
		}
		if caps.MaxParameters <= 0 {
			t.Errorf("MaxParameters = %d, want > 0", caps.MaxParameters)
		}
	})
	t.Run("QuoteIdentRejects", func(t *testing.T) {
		bad := []string{"", "a\x00b", "a\nb", "\xff\xfe", strings.Repeat("x", caps.MaxIdentifierLength+1)}
		for _, name := range bad {
			if q, err := d.QuoteIdent(name); !errors.Is(err, semantic.ErrInvalidIdentifier) {
				t.Errorf("QuoteIdent(%q) = %q, %v; want ErrInvalidIdentifier", name, q, err)
			}
		}
	})
	t.Run("QuoteIdentAccepts", func(t *testing.T) {
		seen := map[string]string{}
		for _, name := range unrepresentable[d.Name()] {
			if _, err := d.QuoteIdent(name); !errors.Is(err, semantic.ErrInvalidIdentifier) {
				t.Errorf("QuoteIdent(%q) = %v, want ErrInvalidIdentifier", name, err)
			}
		}
		for _, name := range quotable(d) {
			q, err := d.QuoteIdent(name)
			if err != nil {
				t.Errorf("QuoteIdent(%q): %v", name, err)
				continue
			}
			if q == name || !utf8.ValidString(q) {
				t.Errorf("QuoteIdent(%q) = %q, want a quoted identifier", name, q)
			}
			if prev, dup := seen[q]; dup {
				t.Errorf("QuoteIdent(%q) and QuoteIdent(%q) both = %q", prev, name, q)
			}
			seen[q] = name
		}
	})
	t.Run("Placeholder", func(t *testing.T) {
		for n := 1; n <= 3; n++ {
			if p := d.Placeholder(n); p == "" {
				t.Errorf("Placeholder(%d) is empty", n)
			}
		}
	})
	t.Run("TruncateTime", func(t *testing.T) {
		for _, typ := range []semantic.DataType{semantic.TypeDate, semantic.TypeTimestamp, semantic.TypeTimestampTZ} {
			for _, g := range semantic.TimeGrains {
				if typ == semantic.TypeDate && g.Finer(semantic.GrainDay) {
					continue
				}
				s, err := d.TruncateTime("x", typ, g)
				if err != nil || !strings.Contains(s, "x") {
					t.Errorf("TruncateTime(x, %s, %s) = %q, %v", typ, g, s, err)
				}
			}
		}
		if _, err := d.TruncateTime("x", semantic.TypeTimestamp, "fortnight"); err == nil {
			t.Error("TruncateTime accepted an unknown grain")
		}
		if _, err := d.TruncateTime("x", semantic.TypeString, semantic.GrainDay); err == nil {
			t.Error("TruncateTime accepted a string expression")
		}
	})
	t.Run("AddInterval", func(t *testing.T) {
		for _, g := range semantic.TimeGrains {
			for _, n := range []int{-1, 0, 12} {
				for _, typ := range []semantic.DataType{semantic.TypeDate, semantic.TypeTimestamp} {
					if typ == semantic.TypeDate && g.Finer(semantic.GrainDay) {
						continue
					}
					s, err := d.AddInterval("x", typ, g, n)
					if err != nil || !strings.Contains(s, "x") {
						t.Errorf("AddInterval(x, %s, %s, %d) = %q, %v", typ, g, n, s, err)
					}
				}
			}
		}
		if _, err := d.AddInterval("x", semantic.TypeTimestamp, "fortnight", 1); err == nil {
			t.Error("AddInterval accepted an unknown grain")
		}
	})
	t.Run("ConvertTimeZone", func(t *testing.T) {
		for _, typ := range []semantic.DataType{semantic.TypeTimestamp, semantic.TypeTimestampTZ} {
			s, err := d.ConvertTimeZone("x", typ, d.Placeholder(1))
			if errors.Is(err, semantic.ErrUnsupported) {
				continue // e.g. SQLite has no time zone database
			}
			if err != nil || !strings.Contains(s, "x") || !strings.Contains(s, d.Placeholder(1)) {
				t.Errorf("ConvertTimeZone(x, %s) = %q, %v", typ, s, err)
			}
		}
		if _, err := d.ConvertTimeZone("x", semantic.TypeString, d.Placeholder(1)); err == nil {
			t.Error("ConvertTimeZone accepted a string expression")
		}
	})
	t.Run("Aggregate", func(t *testing.T) {
		for _, fn := range semantic.AggFuncs {
			s, err := d.Aggregate(fn, "x")
			if errors.Is(err, semantic.ErrUnsupported) {
				continue
			}
			if err != nil || !strings.Contains(s, "x") {
				t.Errorf("Aggregate(%s, x) = %q, %v", fn, s, err)
			}
		}
		if s, err := d.Aggregate(semantic.AggCount, ""); err != nil || s == "" {
			t.Errorf("Aggregate(count, \"\") = %q, %v; want COUNT(*)", s, err)
		}
		if _, err := d.Aggregate("stddev_magic", "x"); err == nil {
			t.Error("Aggregate accepted an unknown function")
		}
	})
	t.Run("Cast", func(t *testing.T) {
		for _, typ := range semantic.DataTypes {
			if typ == semantic.TypeUnknown {
				if _, err := d.Cast("x", typ); err == nil {
					t.Error("Cast to unknown succeeded")
				}
				continue
			}
			s, err := d.Cast("x", typ)
			if errors.Is(err, semantic.ErrUnsupported) {
				continue
			}
			if err != nil || !strings.Contains(s, "x") {
				t.Errorf("Cast(x, %s) = %q, %v", typ, s, err)
			}
		}
	})
	t.Run("LimitOffset", func(t *testing.T) {
		if s := d.LimitOffset(0, 0); s != "" {
			t.Errorf("LimitOffset(0, 0) = %q, want empty", s)
		}
		if s := d.LimitOffset(10, 20); !strings.Contains(s, "10") || !strings.Contains(s, "20") {
			t.Errorf("LimitOffset(10, 20) = %q", s)
		}
	})
}

// Live checks a dialect's runtime semantics against a real database.
func Live(t *testing.T, d semantic.Dialect, q Querier) {
	t.Helper()
	l := &live{d: d, q: q}

	t.Run("QuoteIdentRoundTrip", func(t *testing.T) {
		for _, name := range quotable(d) {
			qi := must(t)(d.QuoteIdent(name))
			cols, rows, err := l.query(t.Context(), "SELECT 1 AS "+qi)
			if err != nil {
				t.Errorf("alias %q (%s): %v", name, qi, err)
				continue
			}
			if len(cols) != 1 || cols[0] != name || len(rows) != 1 {
				t.Errorf("alias %q: columns %q, %d rows", name, cols, len(rows))
			}
		}
	})

	t.Run("Placeholders", func(t *testing.T) {
		sql := "SELECT " + must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeInteger)) + ", " +
			must(t)(d.Cast(semantic.ParamMarker(1), semantic.TypeString))
		row := l.row(t, sql, 7, "x'); DROP TABLE t; --")
		l.expect(t, "placeholder 1", row[0], "7")
		l.expect(t, "placeholder 2", row[1], "x'); DROP TABLE t; --")
	})

	t.Run("TruncateTimestamp", func(t *testing.T) {
		// 2024-03-14 is a Thursday.
		want := map[semantic.TimeGrain]string{
			semantic.GrainSecond:  "2024-03-14 15:09:26",
			semantic.GrainMinute:  "2024-03-14 15:09:00",
			semantic.GrainHour:    "2024-03-14 15:00:00",
			semantic.GrainDay:     "2024-03-14 00:00:00",
			semantic.GrainWeek:    "2024-03-11 00:00:00",
			semantic.GrainMonth:   "2024-03-01 00:00:00",
			semantic.GrainQuarter: "2024-01-01 00:00:00",
			semantic.GrainYear:    "2024-01-01 00:00:00",
		}
		ts := must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeTimestamp))
		for _, g := range semantic.TimeGrains {
			expr := must(t)(d.TruncateTime(ts, semantic.TypeTimestamp, g))
			l.expect(t, string(g), l.scalar(t, "SELECT "+expr, "2024-03-14 15:09:26.5"), want[g])
		}
	})

	t.Run("TruncateTimestampTZ", func(t *testing.T) {
		ts := must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeTimestampTZ))
		expr := must(t)(d.TruncateTime(ts, semantic.TypeTimestampTZ, semantic.GrainDay))
		// 01:30 in UTC+02:00 is still the previous day in UTC.
		l.expect(t, "day", l.scalar(t, "SELECT "+expr, "2024-03-14 01:30:00+02:00"), "2024-03-13 00:00:00")
	})

	t.Run("TruncateDate", func(t *testing.T) {
		want := map[semantic.TimeGrain]string{
			semantic.GrainDay:     "2024-03-14 00:00:00",
			semantic.GrainWeek:    "2024-03-11 00:00:00",
			semantic.GrainMonth:   "2024-03-01 00:00:00",
			semantic.GrainQuarter: "2024-01-01 00:00:00",
			semantic.GrainYear:    "2024-01-01 00:00:00",
		}
		dt := must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeDate))
		for g, w := range want {
			expr := must(t)(d.TruncateTime(dt, semantic.TypeDate, g))
			l.expect(t, string(g), l.scalar(t, "SELECT "+expr, "2024-03-14"), w)
		}
	})

	t.Run("AddInterval", func(t *testing.T) {
		cases := []struct {
			from  string
			grain semantic.TimeGrain
			n     int
			want  string
		}{
			{"2024-01-31", semantic.GrainMonth, 1, "2024-02-29 00:00:00"},
			{"2024-05-31", semantic.GrainQuarter, -1, "2024-02-29 00:00:00"},
			{"2024-02-29", semantic.GrainYear, 1, "2025-02-28 00:00:00"},
			{"2024-01-31", semantic.GrainWeek, 1, "2024-02-07 00:00:00"},
			{"2024-03-01", semantic.GrainDay, -1, "2024-02-29 00:00:00"},
		}
		dt := must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeDate))
		for _, c := range cases {
			expr := must(t)(d.AddInterval(dt, semantic.TypeDate, c.grain, c.n))
			l.expect(t, fmt.Sprintf("%s %+d %s", c.from, c.n, c.grain), l.scalar(t, "SELECT "+expr, c.from), c.want)
		}
		ts := must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeTimestamp))
		expr := must(t)(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainHour, -3))
		l.expect(t, "timestamp -3 hour", l.scalar(t, "SELECT "+expr, "2024-03-01 01:00:00"), "2024-02-29 22:00:00")
		expr = must(t)(d.AddInterval(ts, semantic.TypeTimestamp, semantic.GrainMonth, 1))
		l.expect(t, "timestamp +1 month", l.scalar(t, "SELECT "+expr, "2024-01-31 13:14:15"), "2024-02-29 13:14:15")
	})

	t.Run("ConvertTimeZone", func(t *testing.T) {
		tz, err := d.ConvertTimeZone(must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeTimestampTZ)), semantic.TypeTimestampTZ, semantic.ParamMarker(1))
		if errors.Is(err, semantic.ErrUnsupported) {
			t.Skip(err)
		}
		tz = must(t)(tz, err)
		zone := func(iana string) string {
			if n, ok := d.(semantic.TimeZoneNamer); ok {
				return must(t)(n.TimeZoneName(iana))
			}
			return iana
		}
		l.expect(t, "timestamptz", l.scalar(t, "SELECT "+tz, "2024-07-01 12:00:00+00:00", zone("Europe/Stockholm")), "2024-07-01 14:00:00")
		naive := must(t)(d.ConvertTimeZone(must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeTimestamp)), semantic.TypeTimestamp, semantic.ParamMarker(1)))
		l.expect(t, "timestamp", l.scalar(t, "SELECT "+naive, "2024-01-01 12:00:00", zone("America/New_York")), "2024-01-01 07:00:00")
	})

	values := l.values(t, "1", "2", "2", "", "5")

	t.Run("Aggregate", func(t *testing.T) {
		want := map[semantic.AggFunc]string{
			semantic.AggCount:         "4",
			semantic.AggCountDistinct: "3",
			semantic.AggSum:           "10",
			semantic.AggAvg:           "2.5",
			semantic.AggMin:           "1",
			semantic.AggMax:           "5",
			semantic.AggMedian:        "2",
		}
		v := must(t)(d.QuoteIdent("v"))
		for _, fn := range semantic.AggFuncs {
			agg, err := d.Aggregate(fn, v)
			if errors.Is(err, semantic.ErrUnsupported) {
				continue
			}
			agg = must(t)(d.Cast(must(t)(agg, err), semantic.TypeFloat))
			l.expect(t, string(fn), l.scalar(t, "SELECT "+agg+" FROM "+values), want[fn])
		}
		l.expect(t, "count(*)", l.scalar(t, "SELECT "+must(t)(d.Aggregate(semantic.AggCount, ""))+" FROM "+values), "5")
	})

	t.Run("SafeDivide", func(t *testing.T) {
		p1 := must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeInteger))
		p2 := must(t)(d.Cast(semantic.ParamMarker(1), semantic.TypeInteger))
		l.expect(t, "1/4", l.scalar(t, "SELECT "+d.SafeDivide(p1, p2), 1, 4), "0.25")
		l.expect(t, "1/0", l.scalar(t, "SELECT "+d.SafeDivide(p1, p2), 1, 0), "NULL")
		l.expect(t, "1/NULL", l.scalar(t, "SELECT "+d.SafeDivide(p1, p2), 1, nil), "NULL")
	})

	t.Run("ContainsInsensitive", func(t *testing.T) {
		cases := []struct {
			value, needle string
			want          bool
		}{
			{"Hello_World", "O_W", true},
			{"HELLOxWORLD", "o_w", false}, // '_' must match literally
			{"100% sure", "0% S", true},
			{"1000 sure", "0% s", false}, // '%' must match literally
			{`a\b`, `\`, true},
			{"[x]", "[x", true},
			{"x", "[x]", false}, // '[' must match literally (SQL Server)
		}
		expr := d.ContainsInsensitive(must(t)(d.Cast(semantic.ParamMarker(0), semantic.TypeString)), semantic.ParamMarker(1))
		v := must(t)(d.QuoteIdent("v"))
		for _, c := range cases {
			sql := "SELECT 1 AS " + v + " FROM (SELECT 1 AS " + v + ") s WHERE " + expr
			_, rows, err := l.query(t.Context(), sql, c.value, "%"+semantic.EscapeLikeFor(d, c.needle)+"%")
			if err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
			if got := len(rows) == 1; got != c.want {
				t.Errorf("%q contains %q = %v, want %v", c.value, c.needle, got, c.want)
			}
		}
	})

	t.Run("OrderBy", func(t *testing.T) {
		v := must(t)(d.QuoteIdent("v"))
		l.expectColumn(t, "asc nulls last", "SELECT "+v+" FROM "+values+" ORDER BY "+d.OrderBy(v, false, semantic.NullsLast), "1", "2", "2", "5", "NULL")
		l.expectColumn(t, "desc nulls first", "SELECT "+v+" FROM "+values+" ORDER BY "+d.OrderBy(v, true, semantic.NullsFirst), "NULL", "5", "2", "2", "1")
		l.expectColumn(t, "desc nulls last", "SELECT "+v+" FROM "+values+" ORDER BY "+d.OrderBy(v, true, semantic.NullsLast), "5", "2", "2", "1", "NULL")
	})

	t.Run("LimitOffset", func(t *testing.T) {
		v := must(t)(d.QuoteIdent("v"))
		l.expectColumn(t, "limit 2 offset 1", "SELECT "+v+" FROM "+values+" ORDER BY "+d.OrderBy(v, false, semantic.NullsLast)+" "+d.LimitOffset(2, 1), "2", "2")
	})

	t.Run("BoolLiteral", func(t *testing.T) {
		v := must(t)(d.QuoteIdent("v"))
		for _, b := range []bool{true, false} {
			_, rows, err := l.query(t.Context(), "SELECT "+v+" FROM "+values+" WHERE "+d.BoolLiteral(b))
			if err != nil {
				t.Fatal(err)
			}
			if want := map[bool]int{true: 5, false: 0}[b]; len(rows) != want {
				t.Errorf("WHERE %s: %d rows, want %d", d.BoolLiteral(b), len(rows), want)
			}
		}
	})
}

type live struct {
	d semantic.Dialect
	q Querier
}

// query binds parameter markers with the dialect and runs the statement.
func (l *live) query(ctx context.Context, sql string, args ...any) ([]string, [][]any, error) {
	sql, args, err := semantic.BindParams(l.d, sql, args)
	if err != nil {
		return nil, nil, err
	}
	return l.q.Query(ctx, sql, args...)
}

// values returns a derived table with one integer column "v"; "" is NULL.
func (l *live) values(t *testing.T, vals ...string) string {
	t.Helper()
	v := must(t)(l.d.QuoteIdent("v"))
	parts := make([]string, len(vals))
	for i, s := range vals {
		lit := "NULL"
		if s != "" {
			lit = s
		}
		parts[i] = "SELECT " + must(t)(l.d.Cast(lit, semantic.TypeInteger)) + " AS " + v
	}
	return "(" + strings.Join(parts, " UNION ALL ") + ") " + must(t)(l.d.QuoteIdent("vals"))
}

func (l *live) rows(t *testing.T, sql string, args ...any) [][]any {
	t.Helper()
	_, rows, err := l.query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return rows
}

func (l *live) row(t *testing.T, sql string, args ...any) []any {
	t.Helper()
	rows := l.rows(t, sql, args...)
	if len(rows) != 1 {
		t.Fatalf("%s: %d rows, want 1", sql, len(rows))
	}
	return rows[0]
}

func (l *live) scalar(t *testing.T, sql string, args ...any) any {
	t.Helper()
	row := l.row(t, sql, args...)
	if len(row) != 1 {
		t.Fatalf("%s: %d columns, want 1", sql, len(row))
	}
	return row[0]
}

func (l *live) expect(t *testing.T, what string, got any, want string) {
	t.Helper()
	if g := Normalise(got); g != want {
		t.Errorf("%s: got %s, want %s", what, g, want)
	}
}

func (l *live) expectColumn(t *testing.T, what, sql string, want ...string) {
	t.Helper()
	rows := l.rows(t, sql)
	got := make([]string, len(rows))
	for i, r := range rows {
		got[i] = Normalise(r[0])
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

// Normalise renders a driver value for comparison: NULL as "NULL", dates and
// times as "2006-01-02 15:04:05", and numbers without trailing zeros.
func Normalise(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case time.Time:
		return x.Format(time.DateTime)
	case []byte:
		return normaliseString(string(x))
	case string:
		return normaliseString(x)
	case float32:
		return normaliseFloat(float64(x))
	case float64:
		return normaliseFloat(x)
	case fmt.Stringer:
		return normaliseString(x.String())
	case driver.Valuer:
		// Driver-specific types such as pgtype.Numeric.
		dv, err := x.Value()
		if err != nil {
			return fmt.Sprintf("!%v", err)
		}
		return Normalise(dv)
	default:
		return normaliseString(fmt.Sprint(x))
	}
}

func normaliseString(s string) string {
	for _, layout := range []string{"2006-01-02 15:04:05.999999999Z07:00", "2006-01-02T15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999", time.DateOnly} {
		if ts, err := time.Parse(layout, s); err == nil {
			return ts.Format(time.DateTime)
		}
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && strings.ContainsAny(s, ".eE") {
		return normaliseFloat(f)
	}
	return s
}

func normaliseFloat(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// must returns a function that unwraps a (string, error) result, failing t on error.
func must(t *testing.T) func(string, error) string {
	return func(v string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}
