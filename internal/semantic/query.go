// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

// Query is a semantic query: measures grouped by dimensions, filtered,
// sorted and paged. Fields are named "model.field".
type Query struct {
	Measures   []string       `json:"measures,omitempty"`
	Dimensions []QueryDim     `json:"dimensions,omitempty"`
	Filters    []*QueryFilter `json:"filters,omitempty"`
	// Segments are named filters, as "model.segment".
	Segments []string `json:"segments,omitempty"`
	// Parameters set what-if parameters of models, keyed "model.name". Values
	// are checked against the declared type and range and bound, never
	// interpolated.
	Parameters map[string]any `json:"parameters,omitempty"`
	Sort       []QuerySort    `json:"sort,omitempty"`
	Limit      int64          `json:"limit,omitempty"`
	Offset     int64          `json:"offset,omitempty"`
	// TimeZone is an IANA zone (e.g. "Europe/Stockholm") in which timestamps
	// with time zone are bucketed into time grains. Default UTC.
	TimeZone string `json:"time_zone,omitempty"`
}

// QueryDim selects a dimension, optionally bucketed to a time grain.
type QueryDim struct {
	Field string    `json:"field"`
	Grain TimeGrain `json:"grain,omitempty"`
}

// QueryFilter filters on a dimension (applied to rows before aggregation)
// or a measure (applied to the aggregated result).
type QueryFilter struct {
	Field  string   `json:"field"`
	Op     FilterOp `json:"op"`
	Values []any    `json:"values,omitempty"`
}

// QuerySort orders the result by an output field: a measure, or a dimension
// as selected (with its grain).
type QuerySort struct {
	Field string    `json:"field"`
	Grain TimeGrain `json:"grain,omitempty"`
	Desc  bool      `json:"desc,omitempty"`
}

// Compiled is the result of compiling a query for one dialect.
type Compiled struct {
	// SQL is the statement. It contains only constants, quoted identifiers,
	// placeholders and model-defined raw SQL; never query values.
	SQL string
	// Args are the bound parameter values, in placeholder order.
	Args []any
	// Columns describes the result columns, in order.
	Columns []OutputColumn
	// DataSource is the data source to run SQL on.
	DataSource string
}

// OutputColumn describes one result column.
type OutputColumn struct {
	// Name is the column's name in the result set.
	Name string `json:"name"`
	// Field is the semantic field ("model.field").
	Field string    `json:"field"`
	Grain TimeGrain `json:"grain,omitempty"`
	Kind  string    `json:"kind"` // "dimension" or "measure"
	Type  DataType  `json:"type"`
}

// CompileOptions tunes compilation.
type CompileOptions struct {
	// MaxRows caps Query.Limit; a query without a limit gets MaxRows.
	// Zero means DefaultMaxRows.
	MaxRows int64
	// Policies are the row and column policies to enforce for Principal.
	// When Policies is set, Principal is required (fail closed).
	Policies  *PolicySet
	Principal *Principal
}

// DefaultMaxRows is the row cap when CompileOptions.MaxRows is zero.
const DefaultMaxRows = 10000
