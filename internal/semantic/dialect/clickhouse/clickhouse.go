// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package clickhouse implements semantic.Dialect for ClickHouse 24.3+.
//
// Connectors must set join_use_nulls=1 so that outer joins produce NULL
// rather than type defaults, which the compiler's NULL semantics rely on, and
// cast_string_to_date_time_mode=best_effort so that timestamps with offsets
// parse.
// Time zone arguments must be constants in ClickHouse; the connector binds
// "?" parameters client-side (clickhouse-go escapes them), which satisfies
// that.
package clickhouse

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Dialect is the ClickHouse dialect. The zero value is ready to use.
type Dialect struct{}

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.LikeEscaper     = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the ClickHouse dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "clickhouse" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 1024,
		MaxParameters:       65535,
		FullOuterJoin:       true,
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect. Backquoted identifiers use
// backslash escapes in ClickHouse.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	r := strings.NewReplacer(`\`, `\\`, "`", "\\`")
	return "`" + r.Replace(name) + "`", nil
}

// Placeholder implements semantic.Dialect.
func (Dialect) Placeholder(int) string { return "?" }

var truncFns = map[semantic.TimeGrain]string{
	semantic.GrainMinute: "toStartOfMinute", semantic.GrainHour: "toStartOfHour",
	semantic.GrainDay: "toStartOfDay", semantic.GrainWeek: "toMonday",
	semantic.GrainMonth: "toStartOfMonth", semantic.GrainQuarter: "toStartOfQuarter",
	semantic.GrainYear: "toStartOfYear",
}

// TruncateTime implements semantic.Dialect. toMonday gives ISO weeks.
// Grains of a day or coarser return Date for dates and DateTime otherwise.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	switch t {
	case semantic.TypeDate, semantic.TypeTimestamp:
	case semantic.TypeTimestampTZ:
		expr = "toTimeZone(" + expr + ", 'UTC')"
	default:
		return "", fmt.Errorf("clickhouse: cannot truncate %s to a time grain", t)
	}
	if grain == semantic.GrainSecond {
		return "toStartOfInterval(" + expr + ", INTERVAL 1 SECOND)", nil
	}
	f, ok := truncFns[grain]
	if !ok {
		return "", fmt.Errorf("clickhouse: unknown time grain %q", grain)
	}
	switch {
	case t == semantic.TypeDate && grain == semantic.GrainDay:
		return "toDate(" + expr + ")", nil
	case t == semantic.TypeDate:
		return f + "(" + expr + ")", nil
	case grain.Finer(semantic.GrainDay) || grain == semantic.GrainDay:
		return f + "(" + expr + ")", nil
	default:
		// toMonday and friends return Date; keep timestamps timestamps.
		return "toDateTime(" + f + "(" + expr + "))", nil
	}
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "toTimeZone(" + expr + ", " + tz + ")", nil
	case semantic.TypeTimestamp:
		return "toTimeZone(toDateTime(" + expr + ", 'UTC'), " + tz + ")", nil
	default:
		return "", fmt.Errorf("clickhouse: cannot convert time zone of %s", from)
	}
}

var addFns = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "addSeconds", semantic.GrainMinute: "addMinutes", semantic.GrainHour: "addHours",
	semantic.GrainDay: "addDays", semantic.GrainWeek: "addWeeks", semantic.GrainMonth: "addMonths",
	semantic.GrainQuarter: "addQuarters", semantic.GrainYear: "addYears",
}

// AddInterval implements semantic.Dialect. The add* functions keep the input
// type and clamp month ends.
func (Dialect) AddInterval(expr string, _ semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	f, ok := addFns[grain]
	if !ok {
		return "", fmt.Errorf("clickhouse: unknown time grain %q", grain)
	}
	return f + "(" + expr + ", " + strconv.Itoa(n) + ")", nil
}

// Aggregate implements semantic.Dialect.
func (Dialect) Aggregate(fn semantic.AggFunc, expr string) (string, error) {
	switch fn {
	case semantic.AggCount:
		if expr == "" {
			return "count()", nil
		}
		return "count(" + expr + ")", nil
	case semantic.AggCountDistinct:
		return "uniqExact(" + expr + ")", nil
	case semantic.AggSum:
		return "sum(" + expr + ")", nil
	case semantic.AggAvg:
		return "avg(" + expr + ")", nil
	case semantic.AggMin:
		return "min(" + expr + ")", nil
	case semantic.AggMax:
		return "max(" + expr + ")", nil
	case semantic.AggMedian:
		// Exact and interpolating, like percentile_cont.
		return "quantileExactInclusive(0.5)(" + expr + ")", nil
	default:
		return "", fmt.Errorf("clickhouse: unknown aggregate %q", fn)
	}
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "Nullable(String)",
	semantic.TypeInteger:     "Nullable(Int64)",
	semantic.TypeDecimal:     "Nullable(Decimal(38,10))",
	semantic.TypeFloat:       "Nullable(Float64)",
	semantic.TypeBoolean:     "Nullable(Bool)",
	semantic.TypeDate:        "Nullable(Date32)",
	semantic.TypeTimestamp:   "Nullable(DateTime64(6))",
	semantic.TypeTimestampTZ: "Nullable(DateTime64(6, 'UTC'))",
	semantic.TypeJSON:        "Nullable(String)",
}

// Cast implements semantic.Dialect. Casts are Nullable so NULL survives.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("clickhouse: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS Nullable(Float64)) / nullIf(CAST(" + den + " AS Nullable(Float64)), 0))"
}

// ContainsInsensitive implements semantic.Dialect. ClickHouse LIKE always
// uses '\' as its escape character.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "ilike(" + expr + ", " + pattern + ")"
}

// EscapeLike implements semantic.LikeEscaper: ClickHouse LIKE knows only
// %, _ and the backslash.
func (Dialect) EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

// NullSafeEqual implements semantic.NullSafeEqualer. JOIN ON in ClickHouse
// cannot use OR to match NULLs.
func (Dialect) NullSafeEqual(a, b string) string { return "isNotDistinctFrom(" + a + ", " + b + ")" }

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
		return "1"
	}
	return "0"
}
