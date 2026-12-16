// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package bigquery implements semantic.Dialect for Google BigQuery
// (GoogleSQL). Timestamps without a time zone are DATETIME, timestamps with
// one are TIMESTAMP. Parameters are positional "?" markers, which the
// connector sends as BigQuery query parameters.
package bigquery

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// Dialect is the BigQuery dialect. The zero value is ready to use. ORDER BY
// with NULLS FIRST/LAST, LIMIT/OFFSET and TRUE/FALSE are the same as in the
// postgres dialect, which it embeds.
type Dialect struct{ postgres.Dialect }

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the BigQuery dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "bigquery" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 300,
		MaxParameters:       10000,
		FullOuterJoin:       true,
		AggregateFilter:     false, // no FILTER (WHERE ...); COUNTIF is not general
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect. Backticks delimit the name;
// backslash and backtick are escaped with a backslash.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteByte('`')
	for i := 0; i < len(name); i++ {
		if c := name[i]; c == '`' || c == '\\' {
			b.WriteByte('\\')
		}
		b.WriteByte(name[i])
	}
	b.WriteByte('`')
	return b.String(), nil
}

// Placeholder implements semantic.Dialect.
func (Dialect) Placeholder(int) string { return "?" }

var parts = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "SECOND", semantic.GrainMinute: "MINUTE", semantic.GrainHour: "HOUR",
	semantic.GrainDay: "DAY", semantic.GrainWeek: "WEEK", semantic.GrainMonth: "MONTH",
	semantic.GrainQuarter: "QUARTER", semantic.GrainYear: "YEAR",
}

// TruncateTime implements semantic.Dialect.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	part, ok := parts[grain]
	if !ok {
		return "", fmt.Errorf("bigquery: unknown time grain %q", grain)
	}
	if grain == semantic.GrainWeek {
		part = "WEEK(MONDAY)"
	}
	switch t {
	case semantic.TypeDate:
		if grain.Finer(semantic.GrainDay) {
			return "", fmt.Errorf("bigquery: cannot truncate a date to %s", grain)
		}
		return "DATE_TRUNC(" + expr + ", " + part + ")", nil
	case semantic.TypeTimestamp:
		return "DATETIME_TRUNC(" + expr + ", " + part + ")", nil
	case semantic.TypeTimestampTZ:
		// Truncate in UTC and return a DATETIME, like the other dialects.
		return "DATETIME_TRUNC(DATETIME(" + expr + ", 'UTC'), " + part + ")", nil
	default:
		return "", fmt.Errorf("bigquery: cannot truncate %s to a time grain", t)
	}
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "DATETIME(" + expr + ", " + tz + ")", nil
	case semantic.TypeTimestamp:
		return "DATETIME(TIMESTAMP(" + expr + ", 'UTC'), " + tz + ")", nil
	default:
		return "", fmt.Errorf("bigquery: cannot convert time zone of %s", from)
	}
}

// AddInterval implements semantic.Dialect.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	part, ok := parts[grain]
	if !ok {
		return "", fmt.Errorf("bigquery: unknown time grain %q", grain)
	}
	iv := " INTERVAL " + strconv.Itoa(n) + " " + part + ")"
	switch t {
	case semantic.TypeDate:
		if grain.Finer(semantic.GrainDay) {
			return "DATETIME_ADD(CAST(" + expr + " AS DATETIME)," + iv, nil
		}
		return "DATE_ADD(" + expr + "," + iv, nil
	case semantic.TypeTimestamp:
		return "DATETIME_ADD(" + expr + "," + iv, nil
	default:
		return "", fmt.Errorf("bigquery: cannot add an interval to %s", t)
	}
}

// Aggregate implements semantic.Dialect. BigQuery has no exact median
// aggregate (PERCENTILE_CONT is analytic only), so median is unsupported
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
		return "", semantic.Unsupported("bigquery", "median")
	default:
		return "", fmt.Errorf("bigquery: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "STRING",
	semantic.TypeInteger:     "INT64",
	semantic.TypeDecimal:     "NUMERIC",
	semantic.TypeFloat:       "FLOAT64",
	semantic.TypeBoolean:     "BOOL",
	semantic.TypeDate:        "DATE",
	semantic.TypeTimestamp:   "DATETIME",
	semantic.TypeTimestampTZ: "TIMESTAMP",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	if t == semantic.TypeJSON {
		return "PARSE_JSON(CAST(" + expr + " AS STRING))", nil
	}
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("bigquery: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "SAFE_DIVIDE(CAST(" + num + " AS FLOAT64), CAST(" + den + " AS FLOAT64))"
}

// ContainsInsensitive implements semantic.Dialect. BigQuery's LIKE escapes
// with a backslash and has no ESCAPE clause or ILIKE.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(LOWER(" + expr + ") LIKE LOWER(" + pattern + "))"
}

// NullSafeEqual implements semantic.NullSafeEqualer.
func (Dialect) NullSafeEqual(a, b string) string { return "(" + a + " IS NOT DISTINCT FROM " + b + ")" }
