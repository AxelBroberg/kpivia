// Package snowflake implements semantic.Dialect for Snowflake. Connections
// must run with TIMEZONE=UTC and WEEK_START=1 (the Snowflake connector sets
// both on every statement).
package snowflake

import (
	"fmt"
	"strconv"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// Dialect is the Snowflake dialect. The zero value is ready to use. It
// reuses the postgres dialect for the pieces both engines share (double
// quoted identifiers, LIMIT/OFFSET, NULLS FIRST/LAST, standard aggregates).
type Dialect struct{ postgres.Dialect }

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the Snowflake dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "snowflake" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 255,
		MaxParameters:       16384,
		FullOuterJoin:       true,
		AggregateFilter:     false,
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	out := make([]byte, 0, len(name)+2)
	out = append(out, '"')
	for i := 0; i < len(name); i++ {
		if name[i] == '"' {
			out = append(out, '"')
		}
		out = append(out, name[i])
	}
	return string(append(out, '"')), nil
}

// Placeholder implements semantic.Dialect. The SQL API binds "?" markers
// by position.
func (Dialect) Placeholder(int) string { return "?" }

var units = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "second", semantic.GrainMinute: "minute", semantic.GrainHour: "hour",
	semantic.GrainDay: "day", semantic.GrainWeek: "week", semantic.GrainMonth: "month",
	semantic.GrainQuarter: "quarter", semantic.GrainYear: "year",
}

// TruncateTime implements semantic.Dialect.
func (Dialect) TruncateTime(expr string, t semantic.DataType, grain semantic.TimeGrain) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("snowflake: unknown time grain %q", grain)
	}
	switch t {
	case semantic.TypeDate:
		return "CAST(DATE_TRUNC('" + unit + "', " + expr + ") AS DATE)", nil
	case semantic.TypeTimestamp:
		return "DATE_TRUNC('" + unit + "', " + expr + ")", nil
	case semantic.TypeTimestampTZ:
		return "DATE_TRUNC('" + unit + "', CAST(CONVERT_TIMEZONE('UTC', " + expr + ") AS TIMESTAMP_NTZ))", nil
	default:
		return "", fmt.Errorf("snowflake: cannot truncate %s to a time grain", t)
	}
}

// ConvertTimeZone implements semantic.Dialect.
func (Dialect) ConvertTimeZone(expr string, from semantic.DataType, tz string) (string, error) {
	switch from {
	case semantic.TypeTimestampTZ:
		return "CAST(CONVERT_TIMEZONE(" + tz + ", " + expr + ") AS TIMESTAMP_NTZ)", nil
	case semantic.TypeTimestamp:
		return "CONVERT_TIMEZONE('UTC', " + tz + ", " + expr + ")", nil
	default:
		return "", fmt.Errorf("snowflake: cannot convert time zone of %s", from)
	}
}

// AddInterval implements semantic.Dialect.
func (Dialect) AddInterval(expr string, _ semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	unit, ok := units[grain]
	if !ok {
		return "", fmt.Errorf("snowflake: unknown time grain %q", grain)
	}
	// DATEADD keeps a DATE a DATE for day and coarser units.
	return "DATEADD(" + unit + ", " + strconv.Itoa(n) + ", " + expr + ")", nil
}

// Aggregate implements semantic.Dialect.
func (d Dialect) Aggregate(fn semantic.AggFunc, expr string) (string, error) {
	if fn == semantic.AggMedian {
		return "MEDIAN(" + expr + ")", nil
	}
	return d.Dialect.Aggregate(fn, expr)
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "VARCHAR",
	semantic.TypeInteger:     "NUMBER(38,0)",
	semantic.TypeDecimal:     "NUMBER(38,10)",
	semantic.TypeFloat:       "DOUBLE",
	semantic.TypeBoolean:     "BOOLEAN",
	semantic.TypeDate:        "DATE",
	semantic.TypeTimestamp:   "TIMESTAMP_NTZ",
	semantic.TypeTimestampTZ: "TIMESTAMP_TZ",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	if t == semantic.TypeJSON {
		return "PARSE_JSON(CAST(" + expr + " AS VARCHAR))", nil
	}
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("snowflake: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// SafeDivide implements semantic.Dialect.
func (Dialect) SafeDivide(num, den string) string {
	return "(CAST(" + num + " AS DOUBLE) / NULLIF(CAST(" + den + " AS DOUBLE), 0))"
}

// ContainsInsensitive implements semantic.Dialect. Snowflake string
// literals treat the backslash as an escape character, so the escape
// character is written '\\'.
func (Dialect) ContainsInsensitive(expr, pattern string) string {
	return "(" + expr + ` ILIKE ` + pattern + ` ESCAPE '\\')`
}

// NullSafeEqual implements semantic.NullSafeEqualer.
func (Dialect) NullSafeEqual(a, b string) string { return "EQUAL_NULL(" + a + ", " + b + ")" }
