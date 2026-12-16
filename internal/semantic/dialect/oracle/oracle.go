// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package oracle implements semantic.Dialect for Oracle Database 19c and
// later. Notes for model authors: Oracle stores unquoted names in upper
// case, so a model must quote or match the case Kpivia introspected;
// Oracle treats the empty string as NULL; casts to BOOLEAN and JSON need
// 23ai and 21c respectively.
package oracle

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// Dialect is the Oracle dialect. The zero value is ready to use. NULLS
// FIRST/LAST ordering is the same as in the postgres dialect it embeds.
type Dialect struct{ postgres.Dialect }

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
	_ semantic.LikeEscaper     = Dialect{}
)

// New returns the Oracle dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "oracle" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 128, // bytes, Oracle 12.2 and later
		MaxParameters:       65535,
		FullOuterJoin:       true,
		AggregateFilter:     false,
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect. Oracle cannot represent a double
// quote inside a quoted identifier at all.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	if strings.ContainsRune(name, '"') {
		return "", fmt.Errorf("%w: %q contains a double quote, which Oracle identifiers cannot", semantic.ErrInvalidIdentifier, name)
	}
	// A name with a double quote was rejected above; escaping keeps the
	// quoting safe even if that check were ever relaxed.
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`, nil
}

// Placeholder implements semantic.Dialect.
func (Dialect) Placeholder(n int) string { return ":" + strconv.Itoa(n) }

// truncFormats are the TRUNC format models; weeks start on Monday (IW).
var truncFormats = map[semantic.TimeGrain]string{
	semantic.GrainMinute: "MI", semantic.GrainHour: "HH24", semantic.GrainDay: "DD",
	semantic.GrainWeek: "IW", semantic.GrainMonth: "MM", semantic.GrainQuarter: "Q",
	semantic.GrainYear: "YYYY",
}

// TruncateTime implements semantic.Dialect. TRUNC returns DATE, so the
// result is cast back to TIMESTAMP for timestamps.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	trunc := func(e string) (string, error) {
		if grain == semantic.GrainSecond {
			return "CAST(" + e + " AS DATE)", nil // drops the fraction
		}
		f, ok := truncFormats[grain]
		if !ok {
			return "", fmt.Errorf("oracle: unknown time grain %q", grain)
		}
		return "TRUNC(" + e + ", '" + f + "')", nil
	}
	switch t {
	case semantic.TypeDate:
		if grain.Finer(semantic.GrainDay) {
			return "", fmt.Errorf("oracle: cannot truncate a date to %s", grain)
		}
		return trunc(expr)
	case semantic.TypeTimestamp:
		s, err := trunc(expr)
		if err != nil {
			return "", err
		}
		return "CAST(" + s + " AS TIMESTAMP)", nil
	case semantic.TypeTimestampTZ:
		s, err := trunc("SYS_EXTRACT_UTC(" + expr + ")")
		if err != nil {
			return "", err
		}
		return "CAST(" + s + " AS TIMESTAMP)", nil
	default:
		return "", fmt.Errorf("oracle: cannot truncate %s to a time grain", t)
	}
}

// ConvertTimeZone implements semantic.Dialect. Oracle rejects a bind
// variable directly after AT TIME ZONE (ORA-02000/00907) but accepts it
// inside a function call, hence TO_CHAR.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "CAST(((" + expr + ") AT TIME ZONE TO_CHAR(" + tz + ")) AS TIMESTAMP)", nil
	case semantic.TypeTimestamp:
		return "CAST(((FROM_TZ(CAST(" + expr + " AS TIMESTAMP), 'UTC')) AT TIME ZONE TO_CHAR(" + tz + ")) AS TIMESTAMP)", nil
	default:
		return "", fmt.Errorf("oracle: cannot convert time zone of %s", from)
	}
}

var dsUnits = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "SECOND", semantic.GrainMinute: "MINUTE",
	semantic.GrainHour: "HOUR", semantic.GrainDay: "DAY",
}

// AddInterval implements semantic.Dialect. ADD_MONTHS moves the last day of
// a month to the last day of the target month (28 February + 1 month is 31
// March), so months are added to the first of the month and the day is
// clamped to the length of the target month instead.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	var months int
	switch grain {
	case semantic.GrainMonth:
		months = n
	case semantic.GrainQuarter:
		months = 3 * n
	case semantic.GrainYear:
		months = 12 * n
	case semantic.GrainWeek:
		return daysAdd(expr, t, strconv.Itoa(7*n)), nil
	case semantic.GrainDay:
		return daysAdd(expr, t, strconv.Itoa(n)), nil
	default:
		u, ok := dsUnits[grain]
		if !ok {
			return "", fmt.Errorf("oracle: unknown time grain %q", grain)
		}
		return "(" + asTimestampIf(expr, t, true) + " + NUMTODSINTERVAL(" + strconv.Itoa(n) + ", '" + u + "'))", nil
	}
	first := "ADD_MONTHS(TRUNC(" + expr + ", 'MM'), " + strconv.Itoa(months) + ")"
	day := "LEAST(EXTRACT(DAY FROM " + expr + "), EXTRACT(DAY FROM LAST_DAY(" + first + "))) - 1"
	if t == semantic.TypeDate {
		return "(" + first + " + (" + day + ") + (" + expr + " - TRUNC(" + expr + ")))", nil
	}
	return "(CAST(" + first + " AS TIMESTAMP) + NUMTODSINTERVAL(" + day + ", 'DAY') + (" + expr + " - TRUNC(" + expr + ")))", nil
}

// daysAdd adds whole days: DATE plus a number stays a DATE; a timestamp
// needs an interval to keep its fraction.
func daysAdd(expr string, t semantic.DataType, n string) string {
	if t == semantic.TypeDate {
		return "(" + expr + " + " + n + ")"
	}
	return "(" + expr + " + NUMTODSINTERVAL(" + n + ", 'DAY'))"
}

// asTimestampIf casts a DATE expression to TIMESTAMP when units finer than a
// day are added (the result must keep its time of day as a timestamp).
func asTimestampIf(expr string, t semantic.DataType, finer bool) string {
	if t == semantic.TypeDate && finer {
		return "CAST(" + expr + " AS TIMESTAMP)"
	}
	return expr
}

// Aggregate implements semantic.Dialect.
func (Dialect) Aggregate(fn semantic.AggFunc, expr string) (string, error) {
	switch fn {
	case semantic.AggCount:
		if expr == "" {
			return "COUNT(*)", nil
		}
		return "COUNT(" + expr + ")", nil
	case semantic.AggCountDistinct:
		return "COUNT(DISTINCT " + expr + ")", nil
	case semantic.AggSum:
		return "SUM(" + expr + ")", nil
	case semantic.AggAvg:
		return "AVG(" + expr + ")", nil
	case semantic.AggMin:
		return "MIN(" + expr + ")", nil
	case semantic.AggMax:
		return "MAX(" + expr + ")", nil
	case semantic.AggMedian:
		return "MEDIAN(" + expr + ")", nil
	default:
		return "", fmt.Errorf("oracle: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "VARCHAR2(4000)",
	semantic.TypeInteger:     "NUMBER(19)",
	semantic.TypeDecimal:     "NUMBER(38,10)",
	semantic.TypeFloat:       "BINARY_DOUBLE",
	semantic.TypeBoolean:     "BOOLEAN", // 23ai
	semantic.TypeDate:        "DATE",
	semantic.TypeTimestamp:   "TIMESTAMP(6)",
	semantic.TypeTimestampTZ: "TIMESTAMP WITH TIME ZONE",
	semantic.TypeJSON:        "JSON", // 21c
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("oracle: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS BINARY_DOUBLE) / NULLIF(CAST(" + den + " AS BINARY_DOUBLE), 0))"
}

// ContainsInsensitive implements semantic.Dialect. Oracle has no ILIKE.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(LOWER(" + expr + ") LIKE LOWER(" + pattern + `) ESCAPE '\')`
}

// EscapeLike implements semantic.LikeEscaper. Oracle accepts the escape
// character only before %, _ and itself (anything else is ORA-01424).
func (Dialect) EscapeLike(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\\' || r == '%' || r == '_' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// NullSafeEqual implements semantic.NullSafeEqualer. DECODE treats two NULLs
// as equal.
func (Dialect) NullSafeEqual(a, b string) string { return "(DECODE(" + a + ", " + b + ", 1, 0) = 1)" }

// LimitOffset implements semantic.Dialect (Oracle 12c and later).
func (Dialect) LimitOffset(limit, offset int64) string {
	var parts []string
	if offset > 0 {
		parts = append(parts, "OFFSET "+strconv.FormatInt(offset, 10)+" ROWS")
	}
	if limit > 0 {
		parts = append(parts, "FETCH NEXT "+strconv.FormatInt(limit, 10)+" ROWS ONLY")
	}
	return strings.Join(parts, " ")
}

// BoolLiteral implements semantic.Dialect. Before 23ai Oracle has no
// boolean literals.
func (Dialect) BoolLiteral(b bool) string {
	if b {
		return "1 = 1"
	}
	return "1 = 0"
}
