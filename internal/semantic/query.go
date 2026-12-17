// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

// Query is a semantic query: measures grouped by dimensions, filtered,
// sorted and paged. Fields are named "model.field".
type Query struct {
	Measures   []string       `json:"measures,omitempty"`
	Dimensions []QueryDim     `json:"dimensions,omitempty"`
	Filters    []*QueryFilter `json:"filters,omitempty"`
	// Where is an optional filter group (op "and" or "or") applied together
	// with Filters: the query keeps rows matching every entry of Filters and
	// the group. Groups nest up to MaxFilterDepth levels. Row policies are
	// never part of this tree; they are ANDed outside it.
	Where *QueryFilter `json:"where,omitempty"`
	// Distinct asks for SELECT DISTINCT. It applies to queries that select
	// dimensions only; with measures the query is rejected, because measures
	// already group their rows.
	Distinct bool `json:"distinct,omitempty"`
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
// or a measure (applied to the aggregated result). With Op OpAnd or OpOr it
// is a group instead: it has Filters (leaves or groups) and no Field or
// Values.
type QueryFilter struct {
	Field   string         `json:"field,omitempty"`
	Op      FilterOp       `json:"op"`
	Values  []any          `json:"values,omitempty"`
	Filters []*QueryFilter `json:"filters,omitempty"`
}

// Filter group operators. They are not in FilterOps: a model's segment or
// measure filter is always a single condition.
const (
	OpAnd FilterOp = "and"
	OpOr  FilterOp = "or"
)

// Limits of a query's filter tree. MaxFilterDepth counts group levels, the
// outermost group being level 1.
const (
	MaxFilterDepth = 3
	MaxFilterNodes = 200
)

// IsGroup reports whether f is an AND or OR group.
func (f *QueryFilter) IsGroup() bool { return f != nil && (f.Op == OpAnd || f.Op == OpOr) }

// Leaves calls fn for every filter of the query that names a field, in the
// flat list and in the group tree. Code that looks at which fields a query
// uses must go through Leaves (or AllFilters) so that groups are not missed.
func (q *Query) Leaves(fn func(*QueryFilter)) {
	var walk func(f *QueryFilter)
	walk = func(f *QueryFilter) {
		if f == nil {
			return
		}
		if f.IsGroup() {
			for _, k := range f.Filters {
				walk(k)
			}
			return
		}
		fn(f)
	}
	for _, f := range q.Filters {
		walk(f)
	}
	walk(q.Where)
}

// AllFilters returns the leaf filters of the query, flat list first.
func (q *Query) AllFilters() []*QueryFilter {
	var out []*QueryFilter
	q.Leaves(func(f *QueryFilter) { out = append(out, f) })
	return out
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
