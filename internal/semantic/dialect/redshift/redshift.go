// Package redshift implements semantic.Dialect for Amazon Redshift
// (provisioned and Serverless). Redshift speaks the PostgreSQL wire
// protocol and shares most syntax with PostgreSQL 8.0.2, so the dialect
// starts from the postgres dialect and replaces what Redshift lacks:
// interval multiplication, aggregate FILTER, IS NOT DISTINCT FROM and the
// unbounded TEXT type (Redshift's text is varchar(256)).
package redshift

import (
	"fmt"
	"strconv"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// Dialect is the Redshift dialect. The zero value is ready to use.
type Dialect struct{ postgres.Dialect }

var (
	_ semantic.Dialect         = Dialect{}
	_ semantic.NullSafeEqualer = Dialect{}
)

// New returns the Redshift dialect.
func New() Dialect { return Dialect{} }

// Name implements semantic.Dialect.
func (Dialect) Name() string { return "redshift" }

// Capabilities implements semantic.Dialect.
func (Dialect) Capabilities() semantic.Capabilities {
	return semantic.Capabilities{
		MaxIdentifierLength: 127, // bytes
		MaxParameters:       32767,
		FullOuterJoin:       true,
		AggregateFilter:     false, // FILTER (WHERE ...) is not supported
		WindowFunctions:     true,
	}
}

// QuoteIdent implements semantic.Dialect.
func (d Dialect) QuoteIdent(name string) (string, error) {
	if err := semantic.CheckIdent(name, d.Capabilities().MaxIdentifierLength); err != nil {
		return "", err
	}
	return `"` + replaceQuotes(name) + `"`, nil
}

func replaceQuotes(s string) string {
	out := make([]byte, 0, len(s)+2)
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			out = append(out, '"')
		}
		out = append(out, s[i])
	}
	return string(out)
}

var dateaddUnits = map[semantic.TimeGrain]string{
	semantic.GrainSecond: "second",
	semantic.GrainMinute: "minute",
	semantic.GrainHour:   "hour",
	semantic.GrainDay:    "day",
	semantic.GrainMonth:  "month",
	semantic.GrainYear:   "year",
}

// AddInterval implements semantic.Dialect. Redshift cannot multiply an
// INTERVAL by a number, so it uses DATEADD, which clamps month arithmetic
// to the end of the month and returns a timestamp for dates.
func (Dialect) AddInterval(expr string, t semantic.DataType, grain semantic.TimeGrain, n int) (string, error) {
	var unit string
	switch grain {
	case semantic.GrainWeek:
		unit, n = "day", n*7
	case semantic.GrainQuarter:
		unit, n = "month", n*3
	default:
		u, ok := dateaddUnits[grain]
		if !ok {
			return "", fmt.Errorf("redshift: unknown time grain %q", grain)
		}
		unit = u
	}
	sum := "DATEADD(" + unit + ", " + strconv.Itoa(n) + ", " + expr + ")"
	if t == semantic.TypeDate && !grain.Finer(semantic.GrainDay) {
		return "CAST(" + sum + " AS date)", nil
	}
	return sum, nil
}

var typeNames = map[semantic.DataType]string{
	semantic.TypeString:      "varchar(max)",
	semantic.TypeInteger:     "bigint",
	semantic.TypeDecimal:     "numeric(38,10)", // plain numeric is numeric(18,0)
	semantic.TypeFloat:       "double precision",
	semantic.TypeBoolean:     "boolean",
	semantic.TypeDate:        "date",
	semantic.TypeTimestamp:   "timestamp",
	semantic.TypeTimestampTZ: "timestamptz",
}

// Cast implements semantic.Dialect.
func (Dialect) Cast(expr string, t semantic.DataType) (string, error) {
	if t == semantic.TypeJSON {
		// Redshift's JSON type is SUPER, built from text by JSON_PARSE.
		return "JSON_PARSE(CAST(" + expr + " AS varchar(max)))", nil
	}
	name, ok := typeNames[t]
	if !ok {
		return "", fmt.Errorf("redshift: cannot cast to %q", t)
	}
	return "CAST(" + expr + " AS " + name + ")", nil
}

// NullSafeEqual implements semantic.NullSafeEqualer. Redshift has no
// IS NOT DISTINCT FROM.
func (Dialect) NullSafeEqual(a, b string) string {
	return "(" + a + " = " + b + " OR (" + a + " IS NULL AND " + b + " IS NULL))"
}

// Aggregate implements semantic.Dialect.
func (d Dialect) Aggregate(fn semantic.AggFunc, expr string) (string, error) {
	if fn == semantic.AggMedian {
		return "MEDIAN(" + expr + ")", nil
	}
	return d.Dialect.Aggregate(fn, expr)
}
