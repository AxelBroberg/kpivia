// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package mssql implements semantic.Dialect for SQL Server 2022+ and Azure
// SQL (DATETRUNC needs SQL Server 2022, compatibility level 160).
//
// SQL Server names time zones with Windows names; the dialect implements
// semantic.TimeZoneNamer to translate IANA zones (see zones.go).
package mssql

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Dialect is the SQL Server dialect. The zero value is ready to use.
type Dialect struct{}

var (
	_ semantic.Dialect       = Dialect{}
	_ semantic.TimeZoneNamer = Dialect{}
)

// New returns the SQL Server dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "mssql" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength:  128,
		MaxParameters:        2100,
		FullOuterJoin:        true,
		WindowFunctions:      true,
		LimitRequiresOrderBy: true,
	}
}

// QuoteIdent implements semantic.Dialect.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	return "[" + strings.ReplaceAll(name, "]", "]]") + "]", nil
}

// Placeholder implements semantic.Dialect.
func (Dialect) Placeholder(n int) string { return "@p" + strconv.Itoa(n) }

var units = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "second", semantic.GrainMinute: "minute", semantic.GrainHour: "hour",
	semantic.GrainDay: "day", semantic.GrainWeek: "iso_week", semantic.GrainMonth: "month",
	semantic.GrainQuarter: "quarter", semantic.GrainYear: "year",
}

// TruncateTime implements semantic.Dialect. iso_week starts on Monday
// regardless of SET DATEFIRST.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("mssql: unknown time grain %q", grain)
	}
	switch t {
	case semantic.TypeDate, semantic.TypeTimestamp:
	case semantic.TypeTimestampTZ:
		expr = "CAST(SWITCHOFFSET(" + expr + ", '+00:00') AS datetime2)"
	default:
		return "", fmt.Errorf("mssql: cannot truncate %s to a time grain", t)
	}
	return "DATETRUNC(" + unit + ", " + expr + ")", nil
}

// ConvertTimeZone implements semantic.Dialect. tz must hold a Windows zone
// name (see TimeZoneName).
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "CAST((" + expr + " AT TIME ZONE " + tz + ") AS datetime2)", nil
	case semantic.TypeTimestamp:
		return "CAST(((" + expr + " AT TIME ZONE 'UTC') AT TIME ZONE " + tz + ") AS datetime2)", nil
	default:
		return "", fmt.Errorf("mssql: cannot convert time zone of %s", from)
	}
}

// AddInterval implements semantic.Dialect. DATEADD keeps the input type and
// clamps month ends.
func (Dialect) AddInterval(expr string, _ semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("mssql: unknown time grain %q", grain)
	}
	if grain == semantic.GrainWeek {
		unit = "week"
	}
	return "DATEADD(" + unit + ", " + strconv.Itoa(n) + ", " + expr + ")", nil
}

// Aggregate implements semantic.Dialect. COUNT_BIG avoids int overflow and
// AVG works in float so integer columns do not truncate.
func (Dialect) Aggregate(fn semantic.AggFunc, expr string) (string, error) {
	switch fn {
	case semantic.AggCount:
		if expr == "" {
			return "COUNT_BIG(*)", nil
		}
		return "COUNT_BIG(" + expr + ")", nil
	case semantic.AggCountDistinct:
		return "COUNT_BIG(DISTINCT " + expr + ")", nil
	case semantic.AggSum:
		return "SUM(" + expr + ")", nil
	case semantic.AggAvg:
		return "AVG(CAST(" + expr + " AS float))", nil
	case semantic.AggMin:
		return "MIN(" + expr + ")", nil
	case semantic.AggMax:
		return "MAX(" + expr + ")", nil
	case semantic.AggMedian:
		return "", semantic.Unsupported("mssql", "median (PERCENTILE_CONT is window-only)")
	default:
		return "", fmt.Errorf("mssql: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "nvarchar(max)",
	semantic.TypeInteger:     "bigint",
	semantic.TypeDecimal:     "decimal(38,10)",
	semantic.TypeFloat:       "float",
	semantic.TypeBoolean:     "bit",
	semantic.TypeDate:        "date",
	semantic.TypeTimestamp:   "datetime2",
	semantic.TypeTimestampTZ: "datetimeoffset",
	semantic.TypeJSON:        "nvarchar(max)",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("mssql: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS float) / NULLIF(CAST(" + den + " AS float), 0))"
}

// ContainsInsensitive implements semantic.Dialect.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(LOWER(" + expr + ") LIKE LOWER(" + pattern + `) ESCAPE '\')`
}

// OrderBy implements semantic.Dialect, emulating NULLS FIRST/LAST.
func (Dialect) OrderBy(expr string, desc bool, nulls semantic.NullsOrder) string {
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
	if limit <= 0 && offset <= 0 {
		return ""
	}
	s := "OFFSET " + strconv.FormatInt(max(offset, 0), 10) + " ROWS"
	if limit > 0 {
		s += " FETCH NEXT " + strconv.FormatInt(limit, 10) + " ROWS ONLY"
	}
	return s
}

// BoolLiteral implements semantic.Dialect. SQL Server has no boolean literals.
func (Dialect) BoolLiteral(b bool) string {
	if b {
		return "(1 = 1)"
	}
	return "(1 = 0)"
}

// TimeZoneName implements semantic.TimeZoneNamer.
func (Dialect) TimeZoneName(iana string) (string, error) {
	if w, ok := windowsZones[iana]; ok {
		return w, nil
	}
	return "", fmt.Errorf("%w: SQL Server has no Windows time zone for %q", semantic.ErrUnsupported, iana)
}
