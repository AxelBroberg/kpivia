// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package trino implements semantic.Dialect for Trino (and Starburst). It
// targets the ANSI-style syntax shared by all Trino connectors; the
// connector sends "?" markers as a prepared statement.
package trino

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// Dialect is the Trino dialect. The zero value is ready to use. Double
// quoted identifiers, NULLS FIRST/LAST ordering, IS NOT DISTINCT FROM and
// boolean literals are the same as in the postgres dialect it embeds.
type Dialect struct{ postgres.Dialect }

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the Trino dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "trino" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 128,
		MaxParameters:       10000,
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

var units = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "second", semantic.GrainMinute: "minute", semantic.GrainHour: "hour",
	semantic.GrainDay: "day", semantic.GrainWeek: "week", semantic.GrainMonth: "month",
	semantic.GrainQuarter: "quarter", semantic.GrainYear: "year",
}

// TruncateTime implements semantic.Dialect. date_trunc('week') starts on
// Monday in Trino.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("trino: unknown time grain %q", grain)
	}
	switch t {
	case semantic.TypeDate:
		if grain.Finer(semantic.GrainDay) {
			return "", fmt.Errorf("trino: cannot truncate a date to %s", grain)
		}
		return "date_trunc('" + unit + "', " + expr + ")", nil
	case semantic.TypeTimestamp:
		return "date_trunc('" + unit + "', " + expr + ")", nil
	case semantic.TypeTimestampTZ:
		return "date_trunc('" + unit + "', CAST(at_timezone(" + expr + ", 'UTC') AS timestamp(6)))", nil
	default:
		return "", fmt.Errorf("trino: cannot truncate %s to a time grain", t)
	}
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "CAST(at_timezone(" + expr + ", " + tz + ") AS timestamp(6))", nil
	case semantic.TypeTimestamp:
		return "CAST(at_timezone(with_timezone(" + expr + ", 'UTC'), " + tz + ") AS timestamp(6))", nil
	default:
		return "", fmt.Errorf("trino: cannot convert time zone of %s", from)
	}
}

// AddInterval implements semantic.Dialect.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("trino: unknown time grain %q", grain)
	}
	if t == semantic.TypeDate && grain.Finer(semantic.GrainDay) {
		return "date_add('" + unit + "', " + strconv.Itoa(n) + ", CAST(" + expr + " AS timestamp(6)))", nil
	}
	return "date_add('" + unit + "', " + strconv.Itoa(n) + ", " + expr + ")", nil
}

// Aggregate implements semantic.Dialect. Trino has no exact median
// aggregate (approx_percentile is approximate), so median is unsupported
// rather than silently approximate.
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
		return "", semantic.Unsupported("trino", "median")
	default:
		return "", fmt.Errorf("trino: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "varchar",
	semantic.TypeInteger:     "bigint",
	semantic.TypeDecimal:     "decimal(38, 10)",
	semantic.TypeFloat:       "double",
	semantic.TypeBoolean:     "boolean",
	semantic.TypeDate:        "date",
	semantic.TypeTimestamp:   "timestamp(6)",
	semantic.TypeTimestampTZ: "timestamp(6) with time zone",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	if t == semantic.TypeJSON {
		return "json_parse(CAST(" + expr + " AS varchar))", nil
	}
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("trino: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS double) / NULLIF(CAST(" + den + " AS double), 0))"
}

// ContainsInsensitive implements semantic.Dialect. Trino has no ILIKE.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(lower(" + expr + ") LIKE lower(" + pattern + `) ESCAPE '\')`
}

// NullSafeEqual implements semantic.NullSafeEqualer.
func (Dialect) NullSafeEqual(a, b string) string { return "(" + a + " IS NOT DISTINCT FROM " + b + ")" }

// LimitOffset implements semantic.Dialect. Trino requires OFFSET before
// LIMIT.
func (Dialect) LimitOffset(limit, offset int64) string {
	var parts []string
	if offset > 0 {
		parts = append(parts, "OFFSET "+strconv.FormatInt(offset, 10))
	}
	if limit > 0 {
		parts = append(parts, "LIMIT "+strconv.FormatInt(limit, 10))
	}
	return strings.Join(parts, " ")
}
