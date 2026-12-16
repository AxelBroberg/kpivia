// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package sqlite implements semantic.Dialect for SQLite 3.46+ (for the
// 'floor' date modifier that clamps month ends).
//
// SQLite stores dates and timestamps as ISO 8601 text. Truncation and
// arithmetic use its date functions and return text in the same format.
// SQLite has no time zone database, so ConvertTimeZone is unsupported and
// queries bucket timestamps in UTC only.
package sqlite

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Dialect is the SQLite dialect. The zero value is ready to use.
type Dialect struct{}

var _ semantic.Dialect = Dialect{}

// New returns the SQLite dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "sqlite" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 1024, // SQLite has no limit; keep names sane.
		MaxParameters:       32766,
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
func (Dialect) Placeholder(int) string { return "?" }

// fn returns the SQLite function that formats a result of type t.
func fn(t semantic.DataType) string {
	if t == semantic.TypeDate {
		return "date"
	}
	return "datetime"
}

// TruncateTime implements semantic.Dialect. datetime() normalises values
// with an offset to UTC, which is what TypeTimestampTZ needs.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	switch t {
	case semantic.TypeDate, semantic.TypeTimestamp, semantic.TypeTimestampTZ:
	default:
		return "", fmt.Errorf("sqlite: cannot truncate %s to a time grain", t)
	}
	f := fn(t)
	switch grain {
	case semantic.GrainSecond:
		return "datetime(" + expr + ")", nil
	case semantic.GrainMinute:
		return "strftime('%Y-%m-%d %H:%M:00', " + expr + ")", nil
	case semantic.GrainHour:
		return "strftime('%Y-%m-%d %H:00:00', " + expr + ")", nil
	case semantic.GrainDay:
		return f + "(" + expr + ", 'start of day')", nil
	case semantic.GrainWeek:
		// %w is 0 for Sunday; step back to Monday.
		return f + "(" + expr + ", 'start of day', '-' || ((CAST(strftime('%w', " + expr + ") AS INTEGER) + 6) % 7) || ' days')", nil
	case semantic.GrainMonth:
		return f + "(" + expr + ", 'start of month')", nil
	case semantic.GrainQuarter:
		return f + "(" + expr + ", 'start of month', '-' || ((CAST(strftime('%m', " + expr + ") AS INTEGER) - 1) % 3) || ' months')", nil
	case semantic.GrainYear:
		return f + "(" + expr + ", 'start of year')", nil
	default:
		return "", fmt.Errorf("sqlite: unknown time grain %q", grain)
	}
}

// ConvertTimeZone implements semantic.Dialect: SQLite has no zone database.
func (Dialect) ConvertTimeZone(string, semantic.DataType, string) (string, error) {
	return "", semantic.Unsupported("sqlite", "time zone conversion")
}

// AddInterval implements semantic.Dialect.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	var mod string
	switch grain {
	case semantic.GrainSecond:
		mod = strconv.Itoa(n) + " seconds"
	case semantic.GrainMinute:
		mod = strconv.Itoa(n) + " minutes"
	case semantic.GrainHour:
		mod = strconv.Itoa(n) + " hours"
	case semantic.GrainDay:
		mod = strconv.Itoa(n) + " days"
	case semantic.GrainWeek:
		mod = strconv.Itoa(7*n) + " days"
	case semantic.GrainMonth:
		mod = strconv.Itoa(n) + " months"
	case semantic.GrainQuarter:
		mod = strconv.Itoa(3*n) + " months"
	case semantic.GrainYear:
		mod = strconv.Itoa(n) + " years"
	default:
		return "", fmt.Errorf("sqlite: unknown time grain %q", grain)
	}
	if n >= 0 {
		mod = "+" + mod
	}
	f := fn(t)
	if grain.Finer(semantic.GrainDay) {
		f = "datetime"
	}
	// 'floor' clamps 2024-01-31 +1 month to 2024-02-29 instead of rolling over.
	return f + "(" + expr + ", '" + mod + "', 'floor')", nil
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
		return "", semantic.Unsupported("sqlite", "median")
	default:
		return "", fmt.Errorf("sqlite: unknown aggregate %q", fn)
	}
}

// Cast implements semantic.Dialect. Dates and timestamps are normalised text.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	switch t {
	case semantic.TypeString, semantic.TypeJSON:
		return "CAST(" + expr + " AS TEXT)", nil
	case semantic.TypeInteger, semantic.TypeBoolean:
		return "CAST(" + expr + " AS INTEGER)", nil
	case semantic.TypeDecimal:
		return "CAST(" + expr + " AS NUMERIC)", nil
	case semantic.TypeFloat:
		return "CAST(" + expr + " AS REAL)", nil
	case semantic.TypeDate:
		return "date(" + expr + ")", nil
	case semantic.TypeTimestamp, semantic.TypeTimestampTZ:
		return "datetime(" + expr + ")", nil
	}
	return "", fmt.Errorf("sqlite: cannot cast to %q", t)
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS REAL) / NULLIF(CAST(" + den + " AS REAL), 0))"
}

// ContainsInsensitive implements semantic.Dialect. LIKE is case-insensitive
// for ASCII in SQLite.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(" + expr + " LIKE " + pattern + ` ESCAPE '\')`
}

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
	switch {
	case limit > 0 && offset > 0:
		return "LIMIT " + strconv.FormatInt(limit, 10) + " OFFSET " + strconv.FormatInt(offset, 10)
	case limit > 0:
		return "LIMIT " + strconv.FormatInt(limit, 10)
	case offset > 0:
		return "LIMIT -1 OFFSET " + strconv.FormatInt(offset, 10)
	}
	return ""
}

// BoolLiteral implements semantic.Dialect.
func (Dialect) BoolLiteral(b bool) string {
	if b {
		return "TRUE"
	}
	return "FALSE"
}
