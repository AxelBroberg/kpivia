// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"github.com/apache/arrow-go/v18/arrow"
)

// Type is a logical column type. It is the vocabulary shared by schema
// introspection, query results and the HTTP API, independent of any one
// engine's type names.
type Type string

// Logical types.
const (
	TypeBoolean   Type = "boolean"
	TypeInteger   Type = "integer"   // 64-bit signed integer
	TypeFloat     Type = "float"     // 64-bit IEEE 754
	TypeDecimal   Type = "decimal"   // exact decimal
	TypeString    Type = "string"    // UTF-8 text
	TypeDate      Type = "date"      // calendar date
	TypeTime      Type = "time"      // time of day
	TypeTimestamp Type = "timestamp" // instant, normalised to UTC (microseconds)
	TypeBinary    Type = "binary"    // opaque bytes
	TypeJSON      Type = "json"      // JSON document, carried as text
	TypeUnknown   Type = "unknown"   // anything else, carried as text
)

// Valid reports whether t is one of the declared logical types.
func (t Type) Valid() bool {
	switch t {
	case TypeBoolean, TypeInteger, TypeFloat, TypeDecimal, TypeString, TypeDate,
		TypeTime, TypeTimestamp, TypeBinary, TypeJSON, TypeUnknown:
		return true
	}
	return false
}

// Numeric reports whether values of t are numbers.
func (t Type) Numeric() bool {
	return t == TypeInteger || t == TypeFloat || t == TypeDecimal
}

// MetadataLogicalType is the Arrow field metadata key that carries the
// logical Type of a result column, so that consumers can distinguish, for
// example, JSON from plain text.
const MetadataLogicalType = "kpivia.type"

// ArrowType returns the Arrow data type used to carry values of logical
// type t. Decimals with a known precision of at most 38 digits use
// Decimal128 with the given precision and scale; other decimals are carried
// losslessly as their canonical text. Other types ignore precision and
// scale.
func ArrowType(t Type, precision, scale int32) arrow.DataType {
	switch t {
	case TypeBoolean:
		return arrow.FixedWidthTypes.Boolean
	case TypeInteger:
		return arrow.PrimitiveTypes.Int64
	case TypeFloat:
		return arrow.PrimitiveTypes.Float64
	case TypeDecimal:
		if precision <= 0 || precision > 38 || scale < 0 || scale > precision {
			return arrow.BinaryTypes.String
		}
		return &arrow.Decimal128Type{Precision: precision, Scale: scale}
	case TypeDate:
		return arrow.FixedWidthTypes.Date32
	case TypeTime:
		return arrow.FixedWidthTypes.Time64us
	case TypeTimestamp:
		return &arrow.TimestampType{Unit: arrow.Microsecond, TimeZone: "UTC"}
	case TypeBinary:
		return arrow.BinaryTypes.Binary
	default: // string, json, unknown
		return arrow.BinaryTypes.String
	}
}

// Field returns an Arrow field for a result column of logical type t.
func Field(name string, t Type, nullable bool, precision, scale int32) arrow.Field {
	return arrow.Field{
		Name:     name,
		Type:     ArrowType(t, precision, scale),
		Nullable: nullable,
		Metadata: arrow.NewMetadata([]string{MetadataLogicalType}, []string{string(t)}),
	}
}

// FieldType returns the logical type recorded on an Arrow field by Field,
// falling back to a type inferred from the Arrow data type.
func FieldType(f arrow.Field) Type {
	if i := f.Metadata.FindKey(MetadataLogicalType); i >= 0 {
		if t := Type(f.Metadata.Values()[i]); t.Valid() {
			return t
		}
	}
	switch f.Type.ID() {
	case arrow.BOOL:
		return TypeBoolean
	case arrow.INT8, arrow.INT16, arrow.INT32, arrow.INT64,
		arrow.UINT8, arrow.UINT16, arrow.UINT32, arrow.UINT64:
		return TypeInteger
	case arrow.FLOAT16, arrow.FLOAT32, arrow.FLOAT64:
		return TypeFloat
	case arrow.DECIMAL128, arrow.DECIMAL256:
		return TypeDecimal
	case arrow.STRING, arrow.LARGE_STRING:
		return TypeString
	case arrow.DATE32, arrow.DATE64:
		return TypeDate
	case arrow.TIME32, arrow.TIME64:
		return TypeTime
	case arrow.TIMESTAMP:
		return TypeTimestamp
	case arrow.BINARY, arrow.LARGE_BINARY, arrow.FIXED_SIZE_BINARY:
		return TypeBinary
	}
	return TypeUnknown
}
