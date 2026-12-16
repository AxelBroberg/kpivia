// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package mysql implements semantic.Dialect for MySQL 8.0+ and MariaDB 10.6+.
//
// Time zone conversion uses CONVERT_TZ with IANA names, which needs the
// server's time zone tables loaded (mysql_tzinfo_to_sql); without them the
// conversion yields NULL. Values of TIMESTAMP columns are read in the session
// time zone, which connectors should set to UTC.
package mysql

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Dialect is the MySQL dialect. The zero value is ready to use.
type Dialect struct{}

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the MySQL dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "mysql" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 64,
		MaxParameters:       65535,
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	if strings.HasSuffix(name, " ") {
		// MySQL strips trailing spaces from identifiers.
		return "", fmt.Errorf("%w: %q ends with a space", semantic.ErrInvalidIdentifier, name)
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`", nil
}

// Placeholder implements semantic.Dialect.
func (Dialect) Placeholder(int) string { return "?" }

// utc converts a TIMESTAMP read in the session zone to UTC.
func utc(expr string) string { return "CONVERT_TZ(" + expr + ", @@session.time_zone, '+00:00')" }

// TruncateTime implements semantic.Dialect.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	switch t {
	case semantic.TypeTimestampTZ:
		expr = utc(expr)
	case semantic.TypeTimestamp, semantic.TypeDate:
	default:
		return "", fmt.Errorf("mysql: cannot truncate %s to a time grain", t)
	}
	var day string
	switch grain {
	case semantic.GrainSecond, semantic.GrainMinute, semantic.GrainHour:
		if t == semantic.TypeDate {
			return "", fmt.Errorf("mysql: a date has no %s grain", grain)
		}
		format := map[semantic.TimeGrain]string{
			semantic.GrainSecond: "%Y-%m-%d %H:%i:%s",
			semantic.GrainMinute: "%Y-%m-%d %H:%i:00",
			semantic.GrainHour:   "%Y-%m-%d %H:00:00",
		}[grain]
		return "CAST(DATE_FORMAT(" + expr + ", '" + format + "') AS DATETIME)", nil
	case semantic.GrainDay:
		day = "DATE(" + expr + ")"
	case semantic.GrainWeek:
		day = "DATE_SUB(DATE(" + expr + "), INTERVAL WEEKDAY(" + expr + ") DAY)"
	case semantic.GrainMonth:
		day = "DATE_SUB(DATE(" + expr + "), INTERVAL (DAYOFMONTH(" + expr + ") - 1) DAY)"
	case semantic.GrainQuarter:
		day = "MAKEDATE(YEAR(" + expr + "), 1) + INTERVAL (QUARTER(" + expr + ") - 1) QUARTER"
	case semantic.GrainYear:
		day = "MAKEDATE(YEAR(" + expr + "), 1)"
	default:
		return "", fmt.Errorf("mysql: unknown time grain %q", grain)
	}
	if t == semantic.TypeDate {
		return "CAST(" + day + " AS DATE)", nil
	}
	return "CAST(" + day + " AS DATETIME)", nil
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "CONVERT_TZ(" + expr + ", @@session.time_zone, " + tz + ")", nil
	case semantic.TypeTimestamp:
		return "CONVERT_TZ(" + expr + ", '+00:00', " + tz + ")", nil
	default:
		return "", fmt.Errorf("mysql: cannot convert time zone of %s", from)
	}
}

var units = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "SECOND", semantic.GrainMinute: "MINUTE", semantic.GrainHour: "HOUR",
	semantic.GrainDay: "DAY", semantic.GrainWeek: "WEEK", semantic.GrainMonth: "MONTH",
	semantic.GrainQuarter: "QUARTER", semantic.GrainYear: "YEAR",
}

// AddInterval implements semantic.Dialect. DATE_ADD keeps dates as dates for
// day-or-coarser units and clamps month ends.
func (Dialect) AddInterval(expr string, _ semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("mysql: unknown time grain %q", grain)
	}
	return "DATE_ADD(" + expr + ", INTERVAL " + strconv.Itoa(n) + " " + unit + ")", nil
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
		return "", semantic.Unsupported("mysql", "median")
	default:
		return "", fmt.Errorf("mysql: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "CHAR",
	semantic.TypeInteger:     "SIGNED",
	semantic.TypeDecimal:     "DECIMAL(38,10)",
	semantic.TypeFloat:       "DOUBLE",
	semantic.TypeDate:        "DATE",
	semantic.TypeTimestamp:   "DATETIME(6)",
	semantic.TypeTimestampTZ: "DATETIME(6)",
	semantic.TypeJSON:        "JSON",
}

// Cast implements semantic.Dialect. Timestamps with an offset are converted
// to UTC wall-clock DATETIMEs.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	if t == semantic.TypeBoolean {
		return "(" + expr + " <> 0)", nil
	}
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("mysql: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS DOUBLE) / NULLIF(CAST(" + den + " AS DOUBLE), 0))"
}

// ContainsInsensitive implements semantic.Dialect. CHAR(92) is a backslash
// that works whether or not NO_BACKSLASH_ESCAPES is set.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(LOWER(" + expr + ") LIKE LOWER(" + pattern + ") ESCAPE CHAR(92))"
}

// NullSafeEqual implements semantic.NullSafeEqualer.
func (Dialect) NullSafeEqual(a, b string) string { return "(" + a + " <=> " + b + ")" }

// OrderBy implements semantic.Dialect, emulating NULLS FIRST/LAST.
func (Dialect) OrderBy(expr string, desc bool, nulls semantic.NullsOrder) string {
	return emulatedOrderBy(expr, desc, nulls)
}

func emulatedOrderBy(expr string, desc bool, nulls semantic.NullsOrder) string {
	n := "CASE WHEN " + expr + " IS NULL THEN 1 ELSE 0 END ASC"
	if nulls == semantic.NullsFirst {
		n = "CASE WHEN " + expr + " IS NULL THEN 0 ELSE 1 END ASC"
	}
	dir := " ASC"
	if desc {
		dir = " DESC"
	}
	return n + ", " + expr + dir
}

// LimitOffset implements semantic.Dialect.
func (Dialect) LimitOffset(limit, offset int64) string {
	switch {
	case limit > 0 && offset > 0:
		return "LIMIT " + strconv.FormatInt(limit, 10) + " OFFSET " + strconv.FormatInt(offset, 10)
	case limit > 0:
		return "LIMIT " + strconv.FormatInt(limit, 10)
	case offset > 0:
		// MySQL has no OFFSET without LIMIT; this is its documented idiom.
		return "LIMIT 18446744073709551615 OFFSET " + strconv.FormatInt(offset, 10)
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
