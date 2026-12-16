// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sqlexec

import (
	"math"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

func build(t *testing.T, ct ColumnType, values ...any) arrow.Array {
	t.Helper()
	b := array.NewBuilder(memory.DefaultAllocator, datasource.ArrowType(ct.Type, ct.Precision, ct.Scale))
	defer b.Release()
	for _, v := range values {
		if err := appendValue(b, ct, v); err != nil {
			t.Fatalf("appendValue(%s, %#v): %v", ct.Type, v, err)
		}
	}
	return b.NewArray()
}

func TestAppendValue(t *testing.T) {
	ts := time.Date(2024, 2, 29, 12, 34, 56, 789000000, time.FixedZone("CET", 3600))
	cases := []struct {
		ct     ColumnType
		values []any
		want   []string
	}{
		{ColumnType{Type: datasource.TypeInteger}, []any{int64(1), int32(2), []byte("3"), "4", uint64(5), nil, true},
			[]string{"1", "2", "3", "4", "5", "(null)", "1"}},
		{ColumnType{Type: datasource.TypeFloat}, []any{1.5, float32(2.5), []byte("3.25"), int64(4)},
			[]string{"1.5", "2.5", "3.25", "4"}},
		{ColumnType{Type: datasource.TypeBoolean}, []any{true, int64(0), []byte{1}, []byte("true"), "false"},
			[]string{"true", "false", "true", "true", "false"}},
		{ColumnType{Type: datasource.TypeDecimal, Precision: 10, Scale: 2}, []any{[]byte("12.34"), "-0.5", int64(7), 1.25},
			[]string{"12.34", "-0.5", "7", "1.25"}},
		{ColumnType{Type: datasource.TypeDecimal}, []any{[]byte("123456789012345678901234567890.123456789")},
			[]string{"123456789012345678901234567890.123456789"}},
		{ColumnType{Type: datasource.TypeDate}, []any{ts, []byte("2024-02-29"), "2024-03-01 00:00:00"},
			[]string{"2024-02-29", "2024-02-29", "2024-03-01"}},
		{ColumnType{Type: datasource.TypeTimestamp}, []any{ts, []byte("2024-02-29 11:34:56.789"), "2024-02-29T11:34:56.789Z"},
			[]string{"2024-02-29T11:34:56.789Z", "2024-02-29T11:34:56.789Z", "2024-02-29T11:34:56.789Z"}},
		{ColumnType{Type: datasource.TypeTime}, []any{"13:45:00", []byte("01:02:03.5"), ts, "13:45:00+02"},
			[]string{"13:45:00.000000", "01:02:03.500000", "12:34:56.789000", "13:45:00.000000"}},
		{ColumnType{Type: datasource.TypeString}, []any{"héllo", []byte("x"), int64(5), []byte{0xff, 'a'}},
			[]string{"héllo", "x", "5", "�a"}},
		{ColumnType{Type: datasource.TypeJSON}, []any{[]byte(`{"a":1}`), map[string]int{"b": 2}},
			[]string{`{"a":1}`, `{"b":2}`}},
		{ColumnType{Type: datasource.TypeBinary}, []any{[]byte{1, 2}, "ab"},
			[]string{"AQI=", "YWI="}},
	}
	for _, tc := range cases {
		t.Run(string(tc.ct.Type), func(t *testing.T) {
			arr := build(t, tc.ct, tc.values...)
			defer arr.Release()
			for i, w := range tc.want {
				if got := arr.ValueStr(i); got != w {
					t.Errorf("value %d (%#v) = %q, want %q", i, tc.values[i], got, w)
				}
			}
		})
	}
}

func TestAppendValueErrors(t *testing.T) {
	bad := []struct {
		ct ColumnType
		v  any
	}{
		{ColumnType{Type: datasource.TypeInteger}, "abc"},
		{ColumnType{Type: datasource.TypeInteger}, uint64(math.MaxUint64)},
		{ColumnType{Type: datasource.TypeInteger}, 1.5},
		{ColumnType{Type: datasource.TypeFloat}, "x"},
		{ColumnType{Type: datasource.TypeTimestamp}, "yesterday"},
		{ColumnType{Type: datasource.TypeTime}, "noon"},
		{ColumnType{Type: datasource.TypeDecimal, Precision: 4, Scale: 2}, "12345.6"},
	}
	for _, tc := range bad {
		b := array.NewBuilder(memory.DefaultAllocator, datasource.ArrowType(tc.ct.Type, tc.ct.Precision, tc.ct.Scale))
		if err := appendValue(b, tc.ct, tc.v); err == nil {
			t.Errorf("appendValue(%s, %#v) succeeded", tc.ct.Type, tc.v)
		}
		b.Release()
	}
}

func TestTypeByName(t *testing.T) {
	cases := map[string]datasource.Type{
		"varchar(255)":     datasource.TypeString,
		" numeric(10,2) ":  datasource.TypeDecimal,
		"TIMESTAMPTZ":      datasource.TypeTimestamp,
		"int8":             datasource.TypeInteger,
		"UNSIGNED INT":     datasource.TypeInteger,
		"UNSIGNED BIGINT":  datasource.TypeDecimal,
		"jsonb":            datasource.TypeJSON,
		"bytea":            datasource.TypeBinary,
		"bit":              datasource.TypeBoolean,
		"uniqueidentifier": datasource.TypeString,
	}
	for name, want := range cases {
		got, ok := TypeByName(NormaliseTypeName(name))
		if !ok || got != want {
			t.Errorf("%q: %s %v, want %s", name, got, ok, want)
		}
	}
	if _, ok := TypeByName("GEOMETRY"); ok {
		t.Error("GEOMETRY mapped")
	}
}
