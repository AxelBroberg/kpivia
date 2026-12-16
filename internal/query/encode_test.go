// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package query

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/decimal128"
	"github.com/apache/arrow-go/v18/arrow/memory"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

func TestEncode(t *testing.T) {
	fields := []arrow.Field{
		datasource.Field("i", datasource.TypeInteger, true, 0, 0),
		datasource.Field("f", datasource.TypeFloat, true, 0, 0),
		datasource.Field("d", datasource.TypeDecimal, true, 10, 2),
		datasource.Field("dtext", datasource.TypeDecimal, true, 0, 0),
		datasource.Field("b", datasource.TypeBoolean, true, 0, 0),
		datasource.Field("dt", datasource.TypeDate, true, 0, 0),
		datasource.Field("tm", datasource.TypeTime, true, 0, 0),
		datasource.Field("ts", datasource.TypeTimestamp, true, 0, 0),
		datasource.Field("j", datasource.TypeJSON, true, 0, 0),
		datasource.Field("bin", datasource.TypeBinary, true, 0, 0),
	}
	schema := arrow.NewSchema(fields, nil)
	b := array.NewRecordBuilder(memory.DefaultAllocator, schema)
	defer b.Release()
	ts := time.Date(2024, 2, 29, 12, 34, 56, 789000000, time.UTC)
	b.Field(0).(*array.Int64Builder).AppendValues([]int64{42, 1 << 60}, nil)
	b.Field(1).(*array.Float64Builder).AppendValues([]float64{1.5, math.NaN()}, nil)
	b.Field(2).(*array.Decimal128Builder).Append(decimal128.FromI64(1234))
	b.Field(2).AppendNull()
	b.Field(3).(*array.StringBuilder).AppendValues([]string{"123456789012345678901234567890.5", "0"}, nil)
	b.Field(4).(*array.BooleanBuilder).AppendValues([]bool{true, false}, nil)
	b.Field(5).(*array.Date32Builder).AppendValues([]arrow.Date32{arrow.Date32FromTime(ts), 0}, nil)
	b.Field(6).(*array.Time64Builder).AppendValues([]arrow.Time64{arrow.Time64((13*3600 + 45*60) * 1e6), arrow.Time64(3_723_500_000)}, nil)
	b.Field(7).(*array.TimestampBuilder).AppendValues([]arrow.Timestamp{arrow.Timestamp(ts.UnixMicro()), 0}, nil)
	b.Field(8).(*array.StringBuilder).AppendValues([]string{`{"a":1}`, "[]"}, nil)
	b.Field(9).(*array.BinaryBuilder).AppendValues([][]byte{{1, 2}, nil}, []bool{true, false})
	rec := b.NewRecordBatch()
	defer rec.Release()

	cols := Columns(schema)
	if cols[3].Type != "decimal" || cols[7].Timezone != "UTC" || cols[9].Type != "unknown" {
		t.Fatalf("columns = %+v", cols)
	}
	data := AppendColumns(make([][]any, len(fields)), rec)
	got, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	want := `[[42,"1152921504606846976"],[1.5,"NaN"],["12.34",null],["123456789012345678901234567890.5","0"],` +
		`[true,false],["2024-02-29","1970-01-01"],["13:45:00","01:02:03.500"],` +
		`["2024-02-29T12:34:56.789Z","1970-01-01T00:00:00Z"],["{\"a\":1}","[]"],["AQI=",null]]`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
