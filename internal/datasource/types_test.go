// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"testing"

	"github.com/apache/arrow-go/v18/arrow"
)

func TestFieldRoundTrip(t *testing.T) {
	for _, typ := range []Type{TypeBoolean, TypeInteger, TypeFloat, TypeDecimal, TypeString, TypeDate,
		TypeTime, TypeTimestamp, TypeBinary, TypeJSON, TypeUnknown} {
		f := Field("c", typ, true, 10, 2)
		if got := FieldType(f); got != typ {
			t.Errorf("FieldType(Field(%s)) = %s", typ, got)
		}
		if !typ.Valid() {
			t.Errorf("%s not valid", typ)
		}
	}
	if Type("nope").Valid() {
		t.Error("unknown type valid")
	}
}

func TestArrowTypeDecimal(t *testing.T) {
	if dt, ok := ArrowType(TypeDecimal, 10, 2).(*arrow.Decimal128Type); !ok || dt.Precision != 10 || dt.Scale != 2 {
		t.Errorf("decimal(10,2) = %v", ArrowType(TypeDecimal, 10, 2))
	}
	for _, ps := range [][2]int32{{0, 0}, {39, 2}, {10, 11}, {10, -1}} {
		if got := ArrowType(TypeDecimal, ps[0], ps[1]); got.ID() != arrow.STRING {
			t.Errorf("decimal(%d,%d) = %v, want string", ps[0], ps[1], got)
		}
	}
}

func TestFieldTypeFallback(t *testing.T) {
	cases := map[arrow.DataType]Type{
		arrow.PrimitiveTypes.Int32:    TypeInteger,
		arrow.PrimitiveTypes.Float32:  TypeFloat,
		arrow.BinaryTypes.LargeString: TypeString,
		arrow.FixedWidthTypes.Date64:  TypeDate,
		arrow.FixedWidthTypes.Boolean: TypeBoolean,
		arrow.BinaryTypes.Binary:      TypeBinary,
		arrow.Null:                    TypeUnknown,
	}
	for dt, want := range cases {
		if got := FieldType(arrow.Field{Name: "x", Type: dt}); got != want {
			t.Errorf("%v: %s, want %s", dt, got, want)
		}
	}
}

func TestScopeIncludes(t *testing.T) {
	s := Scope{Schemas: []string{"public"}, Tables: []string{"orders"}}
	if !s.Includes("public", "orders") || s.Includes("other", "orders") || s.Includes("public", "users") {
		t.Error("Scope.Includes wrong")
	}
	if !(Scope{}).Includes("x", "y") {
		t.Error("zero Scope must include everything")
	}
}
