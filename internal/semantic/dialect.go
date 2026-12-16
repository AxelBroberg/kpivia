// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Dialect describes how to write SQL for one database engine. Connectors
// return their Dialect from datasource.Connector.Dialect; the semantic
// compiler is its main caller.
//
// Contract for implementations:
//
//   - Methods taking an expr argument receive an SQL fragment that the
//     compiler already built safely (a quoted column, a placeholder, or
//     another dialect expression). They wrap it; they never parse or escape it.
//   - No method may interpolate a caller-supplied string other than expr
//     arguments and placeholders. Grain and type names come from the closed
//     enums in this package; numbers are formatted with strconv.
//   - Methods return ErrUnsupported (wrapped) for features the engine lacks, so
//     the compiler can report a clear error or fall back.
//   - Implementations are stateless and safe for concurrent use.
//
// The conformance suite in package dialecttest checks these rules and, given a
// live database, the runtime semantics (week start, time zones, NULL handling).
type Dialect interface {
	// Name is a stable, lower-case identifier such as "postgres" or "mysql".
	Name() string

	// Capabilities describes optional engine features.
	Capabilities() Capabilities

	// QuoteIdent quotes a single identifier (schema, table, column or alias).
	// It returns an error wrapping ErrInvalidIdentifier for names the engine
	// cannot represent safely: empty, invalid UTF-8, NUL bytes, or longer than
	// Capabilities().MaxIdentifierLength.
	QuoteIdent(name string) (string, error)

	// Placeholder returns the bind parameter marker for the 1-based ordinal n,
	// for example "$3" (PostgreSQL), "?" (MySQL) or "@p3" (SQL Server).
	Placeholder(n int) string

	// TruncateTime truncates expr, of type t, to the start of grain. Weeks
	// start on Monday (ISO 8601) in every dialect. A TypeDate stays a date;
	// TypeTimestamp stays a timestamp; TypeTimestampTZ is truncated in UTC and
	// yields a timestamp (convert it with ConvertTimeZone first to truncate in
	// another zone).
	TruncateTime(expr string, t DataType, grain TimeGrain) (string, error)

	// ConvertTimeZone converts expr, of type TypeTimestamp (a UTC wall clock)
	// or TypeTimestampTZ, into a timestamp without time zone holding the
	// local wall-clock time in the IANA zone bound at placeholder tz.
	ConvertTimeZone(expr string, from DataType, tz string) (string, error)

	// AddInterval adds n units of grain (n may be negative) to expr, of type
	// t (TypeDate or TypeTimestamp). Adding months clamps to the end of the
	// month. A date stays a date for grains of a day or coarser.
	AddInterval(expr string, t DataType, grain TimeGrain, n int) (string, error)

	// Aggregate applies fn to expr. For AggCount an empty expr means COUNT(*).
	Aggregate(fn AggFunc, expr string) (string, error)

	// Cast converts expr to the engine type that represents t.
	Cast(expr string, t DataType) (string, error)

	// SafeDivide divides num by den as floating point, yielding NULL when den
	// is zero or NULL.
	SafeDivide(num, den string) string

	// ContainsInsensitive matches expr case-insensitively against the LIKE
	// pattern bound at placeholder pattern, using '\' as the escape character
	// (see EscapeLike), independent of server SQL modes.
	ContainsInsensitive(expr, pattern string) string

	// OrderBy renders one ORDER BY term with an explicit NULL placement, so
	// that results sort identically across engines.
	OrderBy(expr string, desc bool, nulls NullsOrder) string

	// LimitOffset renders the clause appended after ORDER BY to page results.
	// limit <= 0 means no limit. When Capabilities().LimitRequiresOrderBy is
	// true, the compiler guarantees an ORDER BY precedes it.
	LimitOffset(limit, offset int64) string

	// BoolLiteral renders a boolean constant usable in a WHERE clause.
	BoolLiteral(b bool) string
}

// TimeZoneNamer is implemented by dialects whose engines name time zones
// differently from IANA (SQL Server uses Windows names) or support only some
// zones. The compiler calls it to translate the IANA zone it binds for
// ConvertTimeZone; an error means the zone is unsupported.
type TimeZoneNamer interface {
	TimeZoneName(iana string) (string, error)
}

// LikeEscaper is implemented by dialects whose LIKE treats escapes
// differently from EscapeLike (ClickHouse has no [ wildcard and does not
// accept escaping other characters). Use EscapeLikeFor rather than calling it.
type LikeEscaper interface {
	EscapeLike(s string) string
}

// EscapeLikeFor escapes s for a LIKE pattern in dialect d.
func EscapeLikeFor(d Dialect, s string) string {
	if e, ok := d.(LikeEscaper); ok {
		return e.EscapeLike(s)
	}
	return EscapeLike(s)
}

// NullSafeEqualer is implemented by dialects with a native NULL-safe
// equality. Use NullSafeEqual rather than calling it.
type NullSafeEqualer interface {
	NullSafeEqual(a, b string) string
}

// NullSafeEqual renders a condition that is true when a and b are equal or
// both NULL, suitable for a JOIN ON clause.
func NullSafeEqual(d Dialect, a, b string) string {
	if n, ok := d.(NullSafeEqualer); ok {
		return n.NullSafeEqual(a, b)
	}
	return "(" + a + " = " + b + " OR (" + a + " IS NULL AND " + b + " IS NULL))"
}

// Capabilities lists optional features and limits of a database engine.
type Capabilities struct {
	// MaxIdentifierLength is the longest identifier in bytes the engine keeps
	// without truncating. QuoteIdent rejects longer names.
	MaxIdentifierLength int
	// MaxParameters is the most bind parameters one statement may carry.
	MaxParameters int
	// FullOuterJoin reports support for FULL OUTER JOIN.
	FullOuterJoin bool
	// AggregateFilter reports support for aggregate FILTER (WHERE ...).
	AggregateFilter bool
	// WindowFunctions reports support for window functions (OVER (...)),
	// needed by cumulative and period-over-period metrics.
	WindowFunctions bool
	// LimitRequiresOrderBy is true when LimitOffset is only valid after an
	// ORDER BY clause (for example OFFSET ... FETCH on SQL Server).
	LimitRequiresOrderBy bool
}

// TimeGrain is a calendar unit for truncation and interval arithmetic.
type TimeGrain string

// Time grains, finest first.
const (
	GrainSecond  TimeGrain = "second"
	GrainMinute  TimeGrain = "minute"
	GrainHour    TimeGrain = "hour"
	GrainDay     TimeGrain = "day"
	GrainWeek    TimeGrain = "week"
	GrainMonth   TimeGrain = "month"
	GrainQuarter TimeGrain = "quarter"
	GrainYear    TimeGrain = "year"
)

// TimeGrains lists every grain, finest first.
var TimeGrains = []TimeGrain{GrainSecond, GrainMinute, GrainHour, GrainDay, GrainWeek, GrainMonth, GrainQuarter, GrainYear}

// Valid reports whether g is a known grain.
func (g TimeGrain) Valid() bool { return g.rank() >= 0 }

// Finer reports whether g is strictly finer than other (day is finer than month).
func (g TimeGrain) Finer(other TimeGrain) bool { return g.rank() < other.rank() }

func (g TimeGrain) rank() int {
	for i, x := range TimeGrains {
		if x == g {
			return i
		}
	}
	return -1
}

// DataType is Kpivia's engine-neutral column type. Connectors map native
// types onto it during schema introspection.
type DataType string

// Data types.
const (
	TypeString      DataType = "string"
	TypeInteger     DataType = "integer"
	TypeDecimal     DataType = "decimal"
	TypeFloat       DataType = "float"
	TypeBoolean     DataType = "boolean"
	TypeDate        DataType = "date"
	TypeTimestamp   DataType = "timestamp"   // without time zone
	TypeTimestampTZ DataType = "timestamptz" // with time zone (an instant)
	TypeJSON        DataType = "json"
	TypeUnknown     DataType = "unknown"
)

// DataTypes lists every data type.
var DataTypes = []DataType{TypeString, TypeInteger, TypeDecimal, TypeFloat, TypeBoolean, TypeDate, TypeTimestamp, TypeTimestampTZ, TypeJSON, TypeUnknown}

// Valid reports whether t is a known data type.
func (t DataType) Valid() bool {
	for _, x := range DataTypes {
		if x == t {
			return true
		}
	}
	return false
}

// Numeric reports whether t holds numbers.
func (t DataType) Numeric() bool {
	return t == TypeInteger || t == TypeDecimal || t == TypeFloat
}

// Temporal reports whether t holds dates or timestamps.
func (t DataType) Temporal() bool {
	return t == TypeDate || t == TypeTimestamp || t == TypeTimestampTZ
}

// AggFunc is an aggregate function.
type AggFunc string

// Aggregate functions.
const (
	AggCount         AggFunc = "count"
	AggCountDistinct AggFunc = "count_distinct"
	AggSum           AggFunc = "sum"
	AggAvg           AggFunc = "avg"
	AggMin           AggFunc = "min"
	AggMax           AggFunc = "max"
	AggMedian        AggFunc = "median"
)

// AggFuncs lists every aggregate function.
var AggFuncs = []AggFunc{AggCount, AggCountDistinct, AggSum, AggAvg, AggMin, AggMax, AggMedian}

// Valid reports whether f is a known aggregate function.
func (f AggFunc) Valid() bool {
	for _, x := range AggFuncs {
		if x == f {
			return true
		}
	}
	return false
}

// Additive reports whether partial results of f can be summed, which matters
// for fan-out protection and re-aggregation.
func (f AggFunc) Additive() bool { return f == AggCount || f == AggSum }

// NullsOrder places NULLs in an ORDER BY term.
type NullsOrder int

// NULL placements.
const (
	NullsLast NullsOrder = iota
	NullsFirst
)

// Errors returned by dialects.
var (
	// ErrUnsupported is returned (wrapped) for features an engine lacks.
	ErrUnsupported = errors.New("semantic: not supported by dialect")
	// ErrInvalidIdentifier is returned (wrapped) by QuoteIdent.
	ErrInvalidIdentifier = errors.New("semantic: invalid identifier")
)

// Unsupported returns an error wrapping ErrUnsupported naming the dialect and feature.
func Unsupported(dialect, feature string) error {
	return fmt.Errorf("%w: %s does not support %s", ErrUnsupported, dialect, feature)
}

// QuoteQualified quotes each part with d and joins them with dots, for
// schema-qualified names such as "sales"."orders".
func QuoteQualified(d Dialect, parts ...string) (string, error) {
	if len(parts) == 0 {
		return "", fmt.Errorf("%w: empty qualified name", ErrInvalidIdentifier)
	}
	quoted := make([]string, len(parts))
	for i, p := range parts {
		q, err := d.QuoteIdent(p)
		if err != nil {
			return "", err
		}
		quoted[i] = q
	}
	return strings.Join(quoted, "."), nil
}

// EscapeLike escapes the LIKE wildcards % and _, SQL Server's [ and the
// escape character '\' in s, so s can be embedded in a bound LIKE pattern
// and match literally.
func EscapeLike(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\\' || r == '%' || r == '_' || r == '[' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// CheckIdent applies the identifier rules every dialect shares: non-empty,
// valid UTF-8, no NUL or other control characters, and at most maxLen bytes
// (maxLen <= 0 means unlimited). Dialects call it from QuoteIdent.
func CheckIdent(name string, maxLen int) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: empty name", ErrInvalidIdentifier)
	case !utf8.ValidString(name):
		return fmt.Errorf("%w: not valid UTF-8", ErrInvalidIdentifier)
	case maxLen > 0 && len(name) > maxLen:
		return fmt.Errorf("%w: %q is longer than %d bytes", ErrInvalidIdentifier, name, maxLen)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: %q contains a control character", ErrInvalidIdentifier, name)
		}
	}
	return nil
}

// Parameter markers stand for bound values while SQL is being assembled.
// NUL bytes cannot occur in quoted identifiers (CheckIdent rejects control
// characters), in dialect constants or in checked raw SQL, so markers are
// unambiguous. BindParams turns them into the dialect's placeholders in
// textual order, which also handles dialects with positional "?"
// placeholders when a dialect method repeats an expression.
const paramMarker = "\x00"

// ParamMarker returns the marker for args[i] (0-based) in SQL passed to BindParams.
func ParamMarker(i int) string { return paramMarker + strconv.Itoa(i) + paramMarker }

// BindParams replaces parameter markers in sql with d's placeholders,
// numbered in textual order, and returns the arguments in that order. A
// marker that occurs twice binds its value twice.
func BindParams(d Dialect, sql string, args []any) (string, []any, error) {
	var b strings.Builder
	var out []any
	for {
		i := strings.Index(sql, paramMarker)
		if i < 0 {
			b.WriteString(sql)
			return b.String(), out, nil
		}
		j := strings.Index(sql[i+1:], paramMarker)
		if j < 0 {
			return "", nil, errors.New("semantic: unterminated parameter marker")
		}
		n, err := strconv.Atoi(sql[i+1 : i+1+j])
		if err != nil || n < 0 || n >= len(args) {
			return "", nil, errors.New("semantic: bad parameter marker")
		}
		b.WriteString(sql[:i])
		out = append(out, args[n])
		b.WriteString(d.Placeholder(len(out)))
		sql = sql[i+1+j+1:]
	}
}
