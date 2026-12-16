// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package databricks implements semantic.Dialect for Databricks SQL
// (Spark SQL on SQL warehouses). It assumes the warehouse's session time
// zone is UTC, the default; the semantic layer converts to other zones
// explicitly. Parameters are named markers (":p1", ":p2") that the
// connector sends as typed statement parameters.
package databricks

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// Dialect is the Databricks dialect. The zero value is ready to use.
// ORDER BY with NULLS FIRST/LAST, LIMIT/OFFSET and TRUE/FALSE are the same
// as in the postgres dialect, which it embeds.
type Dialect struct{ postgres.Dialect }

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the Databricks dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "databricks" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 255,
		MaxParameters:       256,
		FullOuterJoin:       true,
		AggregateFilter:     true,
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect. Backticks delimit the name and
// are escaped by doubling.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`", nil
}

// Placeholder implements semantic.Dialect.
func (Dialect) Placeholder(n int) string { return ":p" + strconv.Itoa(n) }

var units = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "SECOND", semantic.GrainMinute: "MINUTE", semantic.GrainHour: "HOUR",
	semantic.GrainDay: "DAY", semantic.GrainWeek: "WEEK", semantic.GrainMonth: "MONTH",
	semantic.GrainQuarter: "QUARTER", semantic.GrainYear: "YEAR",
}

// TruncateTime implements semantic.Dialect. date_trunc('WEEK') starts on
// Monday.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("databricks: unknown time grain %q", grain)
	}
	switch t {
	case semantic.TypeDate:
		if grain.Finer(semantic.GrainDay) {
			return "", fmt.Errorf("databricks: cannot truncate a date to %s", grain)
		}
		return "CAST(date_trunc('" + unit + "', " + expr + ") AS DATE)", nil
	case semantic.TypeTimestamp:
		return "CAST(date_trunc('" + unit + "', " + expr + ") AS TIMESTAMP_NTZ)", nil
	case semantic.TypeTimestampTZ:
		// With a UTC session, the NTZ cast is the UTC wall clock.
		return "CAST(date_trunc('" + unit + "', CAST(" + expr + " AS TIMESTAMP_NTZ)) AS TIMESTAMP_NTZ)", nil
	default:
		return "", fmt.Errorf("databricks: cannot truncate %s to a time grain", t)
	}
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "CAST(from_utc_timestamp(" + expr + ", " + tz + ") AS TIMESTAMP_NTZ)", nil
	case semantic.TypeTimestamp:
		return "CAST(from_utc_timestamp(CAST(" + expr + " AS TIMESTAMP), " + tz + ") AS TIMESTAMP_NTZ)", nil
	default:
		return "", fmt.Errorf("databricks: cannot convert time zone of %s", from)
	}
}

// AddInterval implements semantic.Dialect.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("databricks: unknown time grain %q", grain)
	}
	sum := "DATEADD(" + unit + ", " + strconv.Itoa(n) + ", " + expr + ")"
	switch t {
	case semantic.TypeDate:
		if grain.Finer(semantic.GrainDay) {
			return "CAST(DATEADD(" + unit + ", " + strconv.Itoa(n) + ", CAST(" + expr + " AS TIMESTAMP_NTZ)) AS TIMESTAMP_NTZ)", nil
		}
		return "CAST(" + sum + " AS DATE)", nil
	case semantic.TypeTimestamp:
		return "CAST(" + sum + " AS TIMESTAMP_NTZ)", nil
	default:
		return "", fmt.Errorf("databricks: cannot add an interval to %s", t)
	}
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
		return "", fmt.Errorf("databricks: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "STRING",
	semantic.TypeInteger:     "BIGINT",
	semantic.TypeDecimal:     "DECIMAL(38, 10)",
	semantic.TypeFloat:       "DOUBLE",
	semantic.TypeBoolean:     "BOOLEAN",
	semantic.TypeDate:        "DATE",
	semantic.TypeTimestamp:   "TIMESTAMP_NTZ",
	semantic.TypeTimestampTZ: "TIMESTAMP",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	if t == semantic.TypeJSON {
		return "parse_json(CAST(" + expr + " AS STRING))", nil
	}
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("databricks: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS DOUBLE) / NULLIF(CAST(" + den + " AS DOUBLE), 0))"
}

// ContainsInsensitive implements semantic.Dialect. The backslash is
// Databricks' default LIKE escape character.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(" + expr + " ILIKE " + pattern + ")"
}

// NullSafeEqual implements semantic.NullSafeEqualer.
func (Dialect) NullSafeEqual(a, b string) string { return "(" + a + " <=> " + b + ")" }
