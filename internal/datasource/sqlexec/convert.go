// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sqlexec

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/decimal128"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// appendValue converts a driver value to the column's logical type and
// appends it to the builder.
func appendValue(b array.Builder, ct ColumnType, v any) error {
	if v == nil {
		b.AppendNull()
		return nil
	}
	switch bb := b.(type) {
	case *array.BooleanBuilder:
		x, err := toBool(v)
		if err != nil {
			return err
		}
		bb.Append(x)
	case *array.Int64Builder:
		x, err := toInt64(v)
		if err != nil {
			return err
		}
		bb.Append(x)
	case *array.Float64Builder:
		x, err := toFloat64(v)
		if err != nil {
			return err
		}
		bb.Append(x)
	case *array.Decimal128Builder:
		dt := bb.Type().(*arrow.Decimal128Type)
		s, err := decimalText(v)
		if err != nil {
			return err
		}
		n, err := decimal128.FromString(s, dt.Precision, dt.Scale)
		if err != nil {
			return fmt.Errorf("decimal %q: %w", s, err)
		}
		bb.Append(n)
	case *array.Date32Builder:
		t, err := toTime(v, true)
		if err != nil {
			return err
		}
		bb.Append(arrow.Date32FromTime(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)))
	case *array.Time64Builder:
		us, err := toTimeOfDay(v)
		if err != nil {
			return err
		}
		bb.Append(arrow.Time64(us))
	case *array.TimestampBuilder:
		t, err := toTime(v, false)
		if err != nil {
			return err
		}
		bb.Append(arrow.Timestamp(t.UTC().UnixMicro()))
	case *array.BinaryBuilder:
		switch x := v.(type) {
		case []byte:
			bb.Append(x)
		case string:
			bb.Append([]byte(x))
		default:
			bb.Append([]byte(fmt.Sprint(x)))
		}
	case *array.StringBuilder:
		s, err := toText(ct.Type, v)
		if err != nil {
			return err
		}
		bb.Append(s)
	default:
		return fmt.Errorf("unsupported builder %T", b)
	}
	return nil
}

func toBool(v any) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case int64:
		return x != 0, nil
	case []byte:
		if len(x) == 1 && (x[0] == 0 || x[0] == 1) { // MySQL BIT(1)
			return x[0] == 1, nil
		}
		return strconv.ParseBool(string(x))
	case string:
		return strconv.ParseBool(x)
	}
	n, err := toInt64(v)
	return n != 0, err
}

func toInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case int16:
		return int64(x), nil
	case int8:
		return int64(x), nil
	case uint8:
		return int64(x), nil
	case uint16:
		return int64(x), nil
	case uint32:
		return int64(x), nil
	case uint64:
		if x > math.MaxInt64 {
			return 0, fmt.Errorf("%d overflows int64", x)
		}
		return int64(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case float64:
		if x != math.Trunc(x) || x > math.MaxInt64 || x < math.MinInt64 {
			return 0, fmt.Errorf("%v is not an integer", x)
		}
		return int64(x), nil
	case []byte:
		return strconv.ParseInt(string(x), 10, 64)
	case string:
		return strconv.ParseInt(x, 10, 64)
	}
	return 0, fmt.Errorf("cannot convert %T to integer", v)
}

func toFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case []byte:
		return strconv.ParseFloat(string(x), 64)
	case string:
		return strconv.ParseFloat(x, 64)
	}
	n, err := toInt64(v)
	return float64(n), err
}

// decimalText renders a numeric driver value as plain decimal text.
func decimalText(v any) (string, error) {
	switch x := v.(type) {
	case []byte:
		return strings.TrimSpace(string(x)), nil
	case string:
		return strings.TrimSpace(x), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case uint64:
		return strconv.FormatUint(x, 10), nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case *big.Int:
		return x.String(), nil
	case *big.Rat:
		return x.FloatString(18), nil
	case fmt.Stringer:
		return x.String(), nil
	}
	n, err := toInt64(v)
	if err != nil {
		return "", fmt.Errorf("cannot convert %T to decimal", v)
	}
	return strconv.FormatInt(n, 10), nil
}

var timestampLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999-07",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02",
}

func toTime(v any, _ bool) (time.Time, error) {
	switch x := v.(type) {
	case time.Time:
		return x, nil
	case []byte:
		return parseTime(string(x))
	case string:
		return parseTime(x)
	}
	return time.Time{}, fmt.Errorf("cannot convert %T to time", v)
}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, l := range timestampLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognised timestamp %q", s)
}

// toTimeOfDay returns microseconds since midnight.
func toTimeOfDay(v any) (int64, error) {
	switch x := v.(type) {
	case time.Time:
		h, m, s := x.Clock()
		return (int64(h)*3600+int64(m)*60+int64(s))*1e6 + int64(x.Nanosecond()/1e3), nil
	case time.Duration:
		return x.Microseconds(), nil
	case []byte:
		return parseTimeOfDay(string(x))
	case string:
		return parseTimeOfDay(x)
	}
	return 0, fmt.Errorf("cannot convert %T to time of day", v)
}

func parseTimeOfDay(s string) (int64, error) {
	s = strings.TrimSpace(s)
	// Drop a zone suffix (Postgres timetz "13:45:00+02").
	if i := strings.IndexAny(s, "+Z"); i > 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "-"); i > 0 {
		s = s[:i]
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("unrecognised time %q", s)
	}
	h, err1 := strconv.ParseInt(parts[0], 10, 64)
	m, err2 := strconv.ParseInt(parts[1], 10, 64)
	sec, err3 := strconv.ParseFloat(parts[2], 64)
	if err := errors.Join(err1, err2, err3); err != nil {
		return 0, fmt.Errorf("unrecognised time %q", s)
	}
	us := (h*3600+m*60)*1e6 + int64(math.Round(sec*1e6))
	if neg {
		us = -us
	}
	return us, nil
}

func toText(t datasource.Type, v any) (string, error) {
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case []byte:
		s = string(x)
	case time.Time:
		s = x.Format(time.RFC3339Nano)
	case fmt.Stringer:
		s = x.String()
	case int64:
		s = strconv.FormatInt(x, 10)
	case float64:
		s = strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		s = strconv.FormatBool(x)
	default:
		if t == datasource.TypeJSON || t == datasource.TypeUnknown {
			b, err := json.Marshal(x)
			if err != nil {
				return "", fmt.Errorf("cannot render %T as text: %w", v, err)
			}
			s = string(b)
		} else {
			s = fmt.Sprint(x)
		}
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	return s, nil
}
