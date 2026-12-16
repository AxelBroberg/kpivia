// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package postgres implements semantic.Dialect for PostgreSQL and
// wire-compatible engines (Supabase, Neon, TimescaleDB).
package postgres

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Dialect is the PostgreSQL dialect. The zero value is ready to use.
type Dialect struct{}

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the PostgreSQL dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "postgres" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 63, // NAMEDATALEN - 1; longer names are silently truncated.
		MaxParameters:       65535,
		FullOuterJoin:       true,
		AggregateFilter:     true,
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`, nil
}

// Placeholder implements semantic.Dialect.
func (Dialect) Placeholder(n int) string { return "$" + strconv.Itoa(n) }

var grainUnits = map[semantic.TimeGrain]string{
	semantic.GrainSecond:  "second",
	semantic.GrainMinute:  "minute",
	semantic.GrainHour:    "hour",
	semantic.GrainDay:     "day",
	semantic.GrainWeek:    "week", // ISO weeks start on Monday.
	semantic.GrainMonth:   "month",
	semantic.GrainQuarter: "quarter",
	semantic.GrainYear:    "year",
}

// TruncateTime implements semantic.Dialect.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	unit, ok := grainUnits[grain]
	if !ok {
		return "", fmt.Errorf("postgres: unknown time grain %q", grain)
	}
	switch t {
	case semantic.TypeDate:
		// date_trunc on a date returns a timestamp; cast it back.
		return "CAST(date_trunc('" + unit + "', " + expr + ") AS date)", nil
	case semantic.TypeTimestamp:
		return "date_trunc('" + unit + "', " + expr + ")", nil
	case semantic.TypeTimestampTZ:
		// Truncating a timestamptz directly would use the session time zone.
		return "date_trunc('" + unit + "', " + expr + " AT TIME ZONE 'UTC')", nil
	default:
		return "", fmt.Errorf("postgres: cannot truncate %s to a time grain", t)
	}
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "(" + expr + " AT TIME ZONE " + tz + ")", nil
	case semantic.TypeTimestamp:
		return "((" + expr + " AT TIME ZONE 'UTC') AT TIME ZONE " + tz + ")", nil
	default:
		return "", fmt.Errorf("postgres: cannot convert time zone of %s", from)
	}
}

// AddInterval implements semantic.Dialect.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	var unit string
	switch grain {
	case semantic.GrainSecond, semantic.GrainMinute, semantic.GrainHour, semantic.GrainDay, semantic.GrainMonth, semantic.GrainYear:
		unit = grainUnits[grain]
	case semantic.GrainWeek:
		unit, n = "day", n*7
	case semantic.GrainQuarter:
		unit, n = "month", n*3
	default:
		return "", fmt.Errorf("postgres: unknown time grain %q", grain)
	}
	sum := "(" + expr + " + " + strconv.Itoa(n) + " * INTERVAL '1 " + unit + "')"
	if t == semantic.TypeDate && !grain.Finer(semantic.GrainDay) {
		return "CAST(" + sum + " AS date)", nil // date + interval is a timestamp
	}
	return sum, nil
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
		return "percentile_cont(0.5) WITHIN GROUP (ORDER BY " + expr + ")", nil
	default:
		return "", fmt.Errorf("postgres: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "text",
	semantic.TypeInteger:     "bigint",
	semantic.TypeDecimal:     "numeric",
	semantic.TypeFloat:       "double precision",
	semantic.TypeBoolean:     "boolean",
	semantic.TypeDate:        "date",
	semantic.TypeTimestamp:   "timestamp",
	semantic.TypeTimestampTZ: "timestamptz",
	semantic.TypeJSON:        "jsonb",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("postgres: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS double precision) / NULLIF(CAST(" + den + " AS double precision), 0))"
}

// ContainsInsensitive implements semantic.Dialect.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(" + expr + ` ILIKE ` + pattern + ` ESCAPE '\')`
}

// NullSafeEqual implements semantic.NullSafeEqualer.
func (Dialect) NullSafeEqual(a, b string) string { return "(" + a + " IS NOT DISTINCT FROM " + b + ")" }

// OrderBy implements semantic.Dialect.
func (Dialect) OrderBy(expr string, desc bool, nulls semantic.NullsOrder) string {
	dir := " ASC"
	if desc {
		dir = " DESC"
	}
	if nulls == semantic.NullsFirst {
		return expr + dir + " NULLS FIRST"
	}
	return expr + dir + " NULLS LAST"
}

// LimitOffset implements semantic.Dialect.
func (Dialect) LimitOffset(limit, offset int64) string {
	var b strings.Builder
	if limit > 0 {
		b.WriteString("LIMIT ")
		b.WriteString(strconv.FormatInt(limit, 10))
	}
	if offset > 0 {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString("OFFSET ")
		b.WriteString(strconv.FormatInt(offset, 10))
	}
	return b.String()
}

// BoolLiteral implements semantic.Dialect.
func (Dialect) BoolLiteral(b bool) string {
	if b {
		return "TRUE"
	}
	return "FALSE"
}
