// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package duckdb implements semantic.Dialect for DuckDB 1.1+ (also
// MotherDuck). Time zone functions need the ICU extension, which official
// builds include.
package duckdb

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Dialect is the DuckDB dialect. The zero value is ready to use.
type Dialect struct{}

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the DuckDB dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "duckdb" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 1024, // DuckDB has no limit; keep names sane.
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
	semantic.GrainSecond: "second", semantic.GrainMinute: "minute", semantic.GrainHour: "hour",
	semantic.GrainDay: "day", semantic.GrainWeek: "week", semantic.GrainMonth: "month",
	semantic.GrainQuarter: "quarter", semantic.GrainYear: "year",
}

// TruncateTime implements semantic.Dialect.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	unit, ok := grainUnits[grain]
	if !ok {
		return "", fmt.Errorf("duckdb: unknown time grain %q", grain)
	}
	switch t {
	case semantic.TypeDate:
		return "CAST(date_trunc('" + unit + "', " + expr + ") AS DATE)", nil
	case semantic.TypeTimestamp:
		return "date_trunc('" + unit + "', " + expr + ")", nil
	case semantic.TypeTimestampTZ:
		// date_trunc on TIMESTAMPTZ would use the session TimeZone.
		return "date_trunc('" + unit + "', timezone('UTC', " + expr + "))", nil
	default:
		return "", fmt.Errorf("duckdb: cannot truncate %s to a time grain", t)
	}
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "timezone(" + tz + ", " + expr + ")", nil
	case semantic.TypeTimestamp:
		return "timezone(" + tz + ", timezone('UTC', " + expr + "))", nil
	default:
		return "", fmt.Errorf("duckdb: cannot convert time zone of %s", from)
	}
}

// AddInterval implements semantic.Dialect.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	var fn string
	switch grain {
	case semantic.GrainSecond:
		fn = "to_seconds"
	case semantic.GrainMinute:
		fn = "to_minutes"
	case semantic.GrainHour:
		fn = "to_hours"
	case semantic.GrainDay:
		fn = "to_days"
	case semantic.GrainWeek:
		fn, n = "to_days", 7*n
	case semantic.GrainMonth:
		fn = "to_months"
	case semantic.GrainQuarter:
		fn, n = "to_months", 3*n
	case semantic.GrainYear:
		fn = "to_years"
	default:
		return "", fmt.Errorf("duckdb: unknown time grain %q", grain)
	}
	sum := "(" + expr + " + " + fn + "(" + strconv.Itoa(n) + "))"
	if t == semantic.TypeDate && !grain.Finer(semantic.GrainDay) {
		return "CAST(" + sum + " AS DATE)", nil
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
		return "quantile_cont(" + expr + ", 0.5)", nil
	default:
		return "", fmt.Errorf("duckdb: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "VARCHAR",
	semantic.TypeInteger:     "BIGINT",
	semantic.TypeDecimal:     "DECIMAL(38,10)",
	semantic.TypeFloat:       "DOUBLE",
	semantic.TypeBoolean:     "BOOLEAN",
	semantic.TypeDate:        "DATE",
	semantic.TypeTimestamp:   "TIMESTAMP",
	semantic.TypeTimestampTZ: "TIMESTAMPTZ",
	semantic.TypeJSON:        "JSON",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("duckdb: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS DOUBLE) / NULLIF(CAST(" + den + " AS DOUBLE), 0))"
}

// ContainsInsensitive implements semantic.Dialect.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(" + expr + " ILIKE " + pattern + ` ESCAPE '\')`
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
	var parts []string
	if limit > 0 {
		parts = append(parts, "LIMIT "+strconv.FormatInt(limit, 10))
	}
	if offset > 0 {
		parts = append(parts, "OFFSET "+strconv.FormatInt(offset, 10))
	}
	return strings.Join(parts, " ")
}

// BoolLiteral implements semantic.Dialect.
func (Dialect) BoolLiteral(b bool) string {
	if b {
		return "TRUE"
	}
	return "FALSE"
}
