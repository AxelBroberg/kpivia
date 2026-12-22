// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package query

import (
	"encoding/base64"
	"math"
	"strconv"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// Column describes a result column in the API's QueryResult contract.
type Column struct {
	Name string
	// Type is one of string, integer, decimal, float, boolean, date,
	// timestamp, time, json, unknown.
	Type string
	// Timezone is "UTC" for timestamps (Kpivia normalises instants to UTC).
	Timezone string
	// Label is the display name and Format the number pattern of the field
	// from the semantic layer; both are empty for plain SQL results and are
	// only filled in for exports.
	Label  string
	Format string
	// Combine says how values of several rows make one (empty, "min", "max"
	// or "none"); filled in with Label and Format.
	Combine string
}

// Columns maps an Arrow schema onto API columns.
func Columns(s *arrow.Schema) []Column {
	out := make([]Column, s.NumFields())
	for i, f := range s.Fields() {
		t := datasource.FieldType(f)
		c := Column{Name: f.Name, Type: apiType(t)}
		if t == datasource.TypeTimestamp {
			c.Timezone = "UTC"
		}
		out[i] = c
	}
	return out
}

func apiType(t datasource.Type) string {
	switch t {
	case datasource.TypeBinary:
		return "unknown" // base64 text
	case datasource.TypeBoolean, datasource.TypeInteger, datasource.TypeFloat, datasource.TypeDecimal,
		datasource.TypeString, datasource.TypeDate, datasource.TypeTime, datasource.TypeTimestamp,
		datasource.TypeJSON:
		return string(t)
	}
	return "unknown"
}

// maxSafeInteger is 2^53-1, the largest integer a JavaScript number holds
// exactly.
const maxSafeInteger = 1<<53 - 1

// AppendColumns appends the cells of rec to data, column-major: data[c] is
// column c. data must have one slice per column. Cells follow the lossless
// encoding of the QueryResult contract: numbers where exact, strings for
// decimals, large integers, dates and times, null for NULL.
func AppendColumns(data [][]any, rec arrow.RecordBatch) [][]any {
	for c := 0; c < int(rec.NumCols()); c++ {
		data[c] = appendCells(data[c], rec.Column(c))
	}
	return data
}

func appendCells(dst []any, col arrow.Array) []any {
	n := col.Len()
	for i := 0; i < n; i++ {
		if col.IsNull(i) {
			dst = append(dst, nil)
			continue
		}
		dst = append(dst, cell(col, i))
	}
	return dst
}

func cell(col arrow.Array, i int) any {
	switch a := col.(type) {
	case *array.Boolean:
		return a.Value(i)
	case *array.Int64:
		v := a.Value(i)
		if v > maxSafeInteger || v < -maxSafeInteger {
			return strconv.FormatInt(v, 10)
		}
		return v
	case *array.Int32:
		return int64(a.Value(i))
	case *array.Float64:
		return float(a.Value(i))
	case *array.Float32:
		return float(float64(a.Value(i)))
	case *array.Decimal128:
		return a.Value(i).ToString(a.DataType().(*arrow.Decimal128Type).Scale)
	case *array.String:
		return a.Value(i)
	case *array.LargeString:
		return a.Value(i)
	case *array.Binary:
		return base64.StdEncoding.EncodeToString(a.Value(i))
	case *array.Date32:
		return a.Value(i).ToTime().Format(time.DateOnly)
	case *array.Time64:
		return formatTimeOfDay(int64(a.Value(i)), a.DataType().(*arrow.Time64Type).Unit)
	case *array.Timestamp:
		unit := a.DataType().(*arrow.TimestampType).Unit
		return a.Value(i).ToTime(unit).UTC().Format(time.RFC3339Nano)
	}
	return col.ValueStr(i)
}

// float encodes non-finite values as strings, which JSON numbers cannot
// represent.
func float(v float64) any {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	}
	return v
}

func formatTimeOfDay(v int64, unit arrow.TimeUnit) string {
	var us int64
	switch unit {
	case arrow.Nanosecond:
		us = v / 1000
	case arrow.Microsecond:
		us = v
	default:
		us = v * 1000
	}
	neg := us < 0
	if neg {
		us = -us
	}
	h, rem := us/3_600_000_000, us%3_600_000_000
	m, rem := rem/60_000_000, rem%60_000_000
	s, frac := rem/1_000_000, rem%1_000_000
	out := pad2(h) + ":" + pad2(m) + ":" + pad2(s)
	if frac != 0 {
		f := strconv.FormatInt(frac+1_000_000, 10)[1:]
		for len(f) > 3 && f[len(f)-1] == '0' {
			f = f[:len(f)-1]
		}
		out += "." + f
	}
	if neg {
		out = "-" + out
	}
	return out
}

func pad2(v int64) string {
	if v < 10 {
		return "0" + strconv.FormatInt(v, 10)
	}
	return strconv.FormatInt(v, 10)
}
