// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"encoding/json"
	"fmt"
	"math"
)

// CurrentVersion is the version of the model definition format. Files declare
// it as `version: 1`; the loader rejects versions it does not know.
const CurrentVersion = 1

// Project is a set of models that can reference each other through joins. It
// is the unit of validation: a model is only valid within its project.
type Project struct {
	Version int      `json:"version" yaml:"version"`
	Models  []*Model `json:"models" yaml:"models"`
}

// Model wraps one table (or SQL query) of a data source and declares the
// business vocabulary on top of it.
type Model struct {
	// Name is the model's identifier: lower-case letters, digits and
	// underscores, starting with a letter (see ValidName).
	Name        string `json:"name" yaml:"name"`
	Label       string `json:"label,omitempty" yaml:"label,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	// DataSource names the data source the model reads from.
	DataSource string `json:"data_source" yaml:"data_source"`
	// Table is the source table. Exactly one of Table and SQL is set.
	Table *TableRef `json:"table,omitempty" yaml:"table,omitempty"`
	// SQL is a SELECT statement used as the model's source. It is raw SQL:
	// saving a model with SQL needs the raw SQL permission on the data source.
	SQL string `json:"sql,omitempty" yaml:"sql,omitempty"`
	// PrimaryKey lists the columns that identify a row. It enables fan-out
	// protection when the model is on the "many" side of a join.
	PrimaryKey []string `json:"primary_key,omitempty" yaml:"primary_key,omitempty"`

	Dimensions []*Dimension `json:"dimensions,omitempty" yaml:"dimensions,omitempty"`
	Measures   []*Measure   `json:"measures,omitempty" yaml:"measures,omitempty"`
	Metrics    []*Metric    `json:"metrics,omitempty" yaml:"metrics,omitempty"`
	Joins      []*Join      `json:"joins,omitempty" yaml:"joins,omitempty"`
	Segments   []*Segment   `json:"segments,omitempty" yaml:"segments,omitempty"`
	// Parameters declare what-if inputs that derived metrics use as
	// ${param:name}. Queries supply typed values; the default applies
	// otherwise.
	Parameters []*Parameter `json:"parameters,omitempty" yaml:"parameters,omitempty"`

	// Owner is an optional contact (user or team) responsible for the model.
	Owner string `json:"owner,omitempty" yaml:"owner,omitempty"`
	// Certified marks a model reviewed by its owner.
	Certified bool `json:"certified,omitempty" yaml:"certified,omitempty"`
	// Deprecated marks a model that should no longer be used. Everything
	// built on it is flagged in lineage and search.
	Deprecated bool     `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`
	Tags       []string `json:"tags,omitempty" yaml:"tags,omitempty"`
}

// ParameterType is the type of a what-if parameter.
type ParameterType string

// Parameter types.
const (
	ParamNumber  ParameterType = "number"
	ParamInteger ParameterType = "integer"
)

// Parameter is a typed what-if input of a model: a growth rate, a price
// change, a forecast assumption. Values reach SQL only as bound parameters of
// derived metrics, never as SQL text.
type Parameter struct {
	Name        string        `json:"name" yaml:"name"`
	Label       string        `json:"label,omitempty" yaml:"label,omitempty"`
	Description string        `json:"description,omitempty" yaml:"description,omitempty"`
	Type        ParameterType `json:"type" yaml:"type"`
	// Default applies when a query does not set the parameter.
	Default float64  `json:"default" yaml:"default"`
	Min     *float64 `json:"min,omitempty" yaml:"min,omitempty"`
	Max     *float64 `json:"max,omitempty" yaml:"max,omitempty"`
}

// Parameter returns the parameter called name, or nil.
func (m *Model) Parameter(name string) *Parameter {
	for _, x := range m.Parameters {
		if x != nil && x.Name == name {
			return x
		}
	}
	return nil
}

// Check validates a value against the parameter's type and range and returns
// it as a float64.
func (x *Parameter) Check(v any) (float64, error) {
	var f float64
	switch n := v.(type) {
	case float64:
		f = n
	case int:
		f = float64(n)
	case int64:
		f = float64(n)
	case json.Number:
		g, err := n.Float64()
		if err != nil {
			return 0, fmt.Errorf("parameter %q must be a number", x.Name)
		}
		f = g
	default:
		return 0, fmt.Errorf("parameter %q must be a number", x.Name)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("parameter %q must be a finite number", x.Name)
	}
	if x.Type == ParamInteger && f != math.Trunc(f) {
		return 0, fmt.Errorf("parameter %q must be a whole number", x.Name)
	}
	if (x.Min != nil && f < *x.Min) || (x.Max != nil && f > *x.Max) {
		return 0, fmt.Errorf("parameter %q is outside its allowed range", x.Name)
	}
	return f, nil
}

// TableRef names a table in a data source.
type TableRef struct {
	Catalog string `json:"catalog,omitempty" yaml:"catalog,omitempty"`
	Schema  string `json:"schema,omitempty" yaml:"schema,omitempty"`
	Name    string `json:"name" yaml:"name"`
}

// Parts returns the non-empty name parts, outermost first.
func (t TableRef) Parts() []string {
	var p []string
	for _, s := range []string{t.Catalog, t.Schema, t.Name} {
		if s != "" {
			p = append(p, s)
		}
	}
	return p
}

// Dimension is an attribute to group or filter by.
type Dimension struct {
	Name        string   `json:"name" yaml:"name"`
	Label       string   `json:"label,omitempty" yaml:"label,omitempty"`
	Description string   `json:"description,omitempty" yaml:"description,omitempty"`
	Type        DataType `json:"type" yaml:"type"`
	// Column is the source column. Defaults to Name when neither Column nor
	// Expr is set.
	Column string `json:"column,omitempty" yaml:"column,omitempty"`
	// Expr is a raw SQL expression over the model's columns, which are
	// referenced as ${column}. Saving it needs the raw SQL permission.
	Expr string `json:"expr,omitempty" yaml:"expr,omitempty"`
	// TimeGrains restricts the grains offered for a temporal dimension.
	// Empty means every grain the type supports.
	TimeGrains []TimeGrain `json:"time_grains,omitempty" yaml:"time_grains,omitempty"`
	Format     string      `json:"format,omitempty" yaml:"format,omitempty"`
	Hidden     bool        `json:"hidden,omitempty" yaml:"hidden,omitempty"`
	// Deprecated flags the field as one to stop using; dependants are flagged.
	Deprecated bool `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`
	// PII tags personal data so that column policies can mask it.
	PII PIIKind `json:"pii,omitempty" yaml:"pii,omitempty"`
}

// Measure is an aggregation over a model's rows.
type Measure struct {
	Name        string  `json:"name" yaml:"name"`
	Label       string  `json:"label,omitempty" yaml:"label,omitempty"`
	Description string  `json:"description,omitempty" yaml:"description,omitempty"`
	Agg         AggFunc `json:"agg" yaml:"agg"`
	// Column is the aggregated column; empty with agg count means COUNT(*).
	Column string `json:"column,omitempty" yaml:"column,omitempty"`
	// Expr is a raw SQL expression to aggregate (see Dimension.Expr).
	Expr string `json:"expr,omitempty" yaml:"expr,omitempty"`
	// Filters restrict the rows the measure aggregates (for example
	// "revenue from completed orders").
	Filters []*Filter `json:"filters,omitempty" yaml:"filters,omitempty"`
	Format  string    `json:"format,omitempty" yaml:"format,omitempty"`
	Hidden  bool      `json:"hidden,omitempty" yaml:"hidden,omitempty"`
	// Deprecated flags the field as one to stop using; dependants are flagged.
	Deprecated bool `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`
}

// Metric is a calculation over measures (#31): a ratio, an arithmetic
// expression, a running total or a period-over-period comparison. Metrics
// never contain raw SQL.
type Metric struct {
	Name        string     `json:"name" yaml:"name"`
	Label       string     `json:"label,omitempty" yaml:"label,omitempty"`
	Description string     `json:"description,omitempty" yaml:"description,omitempty"`
	Type        MetricType `json:"type" yaml:"type"`

	// Ratio: Numerator / Denominator, NULL when the denominator is 0.
	// References are measures or metrics, local ("revenue") or qualified
	// with a joined model ("customers.customer_count").
	Numerator   string `json:"numerator,omitempty" yaml:"numerator,omitempty"`
	Denominator string `json:"denominator,omitempty" yaml:"denominator,omitempty"`

	// Derived: arithmetic over ${references} and numbers with + - * / and
	// parentheses, e.g. "${revenue} - ${cost}". Division is NULL-safe.
	Expr string `json:"expr,omitempty" yaml:"expr,omitempty"`

	// Cumulative and period-over-period: the measure (of this model) and
	// the time dimension it runs along. The query must select that
	// dimension with a grain.
	Measure       string `json:"measure,omitempty" yaml:"measure,omitempty"`
	TimeDimension string `json:"time_dimension,omitempty" yaml:"time_dimension,omitempty"`

	// Period-over-period: compare with the value Offset periods of Grain
	// earlier (Offset 1, Grain year is year over year).
	Grain      TimeGrain  `json:"grain,omitempty" yaml:"grain,omitempty"`
	Offset     int        `json:"offset,omitempty" yaml:"offset,omitempty"`
	Comparison Comparison `json:"comparison,omitempty" yaml:"comparison,omitempty"`

	Format string `json:"format,omitempty" yaml:"format,omitempty"`
	Hidden bool   `json:"hidden,omitempty" yaml:"hidden,omitempty"`
	// Deprecated flags the field as one to stop using; dependants are flagged.
	Deprecated bool `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`
}

// MetricType is the kind of metric.
type MetricType string

// Metric types.
const (
	MetricRatio            MetricType = "ratio"
	MetricDerived          MetricType = "derived"
	MetricCumulative       MetricType = "cumulative"
	MetricPeriodOverPeriod MetricType = "period_over_period"
)

// MetricTypes lists every metric type.
var MetricTypes = []MetricType{MetricRatio, MetricDerived, MetricCumulative, MetricPeriodOverPeriod}

// Comparison is how a period-over-period metric compares periods.
type Comparison string

// Comparisons. ComparisonRatio is the relative change (current / previous - 1).
const (
	ComparisonPrevious   Comparison = "previous"
	ComparisonDifference Comparison = "difference"
	ComparisonRatio      Comparison = "ratio"
)

// Join links a model to another model. Joins are declared on the model that
// holds the foreign key, usually the "many" side.
type Join struct {
	// Model is the name of the joined model.
	Model string `json:"model" yaml:"model"`
	// Relationship is the cardinality from this model to the joined model.
	Relationship Relationship `json:"relationship" yaml:"relationship"`
	// On lists column pairs that must be equal.
	On []JoinKey `json:"on" yaml:"on"`
	// Type is left (default) or inner.
	Type JoinType `json:"type,omitempty" yaml:"type,omitempty"`
}

// JoinKey equates a column of this model with a column of the joined model.
type JoinKey struct {
	From string `json:"from" yaml:"from"`
	To   string `json:"to" yaml:"to"`
}

// Segment is a named, reusable filter.
type Segment struct {
	Name        string    `json:"name" yaml:"name"`
	Label       string    `json:"label,omitempty" yaml:"label,omitempty"`
	Description string    `json:"description,omitempty" yaml:"description,omitempty"`
	Filters     []*Filter `json:"filters" yaml:"filters"`
}

// Filter compares a dimension with values. Filters in a list are ANDed.
type Filter struct {
	// Dimension is a dimension name, optionally qualified with a joined
	// model as "model.dimension".
	Dimension string   `json:"dimension" yaml:"dimension"`
	Op        FilterOp `json:"op" yaml:"op"`
	// Values are scalars (string, number, boolean). Their count depends on Op.
	Values []any `json:"values,omitempty" yaml:"values,omitempty"`
}

// Relationship is a join cardinality.
type Relationship string

// Relationships.
const (
	ManyToOne  Relationship = "many_to_one"
	OneToOne   Relationship = "one_to_one"
	OneToMany  Relationship = "one_to_many"
	ManyToMany Relationship = "many_to_many"
)

// Fans reports whether following the join can multiply rows of the source model.
func (r Relationship) Fans() bool { return r == OneToMany || r == ManyToMany }

// JoinType is the SQL join type.
type JoinType string

// Join types.
const (
	JoinLeft  JoinType = "left"
	JoinInner JoinType = "inner"
)

// PIIKind classifies personal data in a dimension.
type PIIKind string

// PII kinds. PIIOther covers personal data without a more specific kind.
const (
	PIINone    PIIKind = ""
	PIIName    PIIKind = "name"
	PIIEmail   PIIKind = "email"
	PIIPhone   PIIKind = "phone"
	PIIAddress PIIKind = "address"
	PIIID      PIIKind = "national_id"
	PIIIP      PIIKind = "ip_address"
	PIIOther   PIIKind = "other"
)

// PIIKinds lists every PII kind except PIINone.
var PIIKinds = []PIIKind{PIIName, PIIEmail, PIIPhone, PIIAddress, PIIID, PIIIP, PIIOther}

// FilterOp is a filter operator.
type FilterOp string

// Filter operators.
const (
	OpEq          FilterOp = "eq"
	OpNeq         FilterOp = "neq"
	OpIn          FilterOp = "in"
	OpNotIn       FilterOp = "not_in"
	OpGt          FilterOp = "gt"
	OpGte         FilterOp = "gte"
	OpLt          FilterOp = "lt"
	OpLte         FilterOp = "lte"
	OpBetween     FilterOp = "between"
	OpContains    FilterOp = "contains"
	OpNotContains FilterOp = "not_contains"
	OpStartsWith  FilterOp = "starts_with"
	OpEndsWith    FilterOp = "ends_with"
	OpNotBetween  FilterOp = "not_between"
	OpIsNull      FilterOp = "is_null"
	OpNotNull     FilterOp = "not_null"
)

// FilterOps lists every operator.
var FilterOps = []FilterOp{OpEq, OpNeq, OpIn, OpNotIn, OpGt, OpGte, OpLt, OpLte, OpBetween, OpContains, OpNotContains, OpStartsWith, OpEndsWith, OpNotBetween, OpIsNull, OpNotNull}

// Arity returns the number of values op takes: min and max (-1 means unbounded).
func (op FilterOp) Arity() (lo, hi int) {
	switch op {
	case OpIsNull, OpNotNull:
		return 0, 0
	case OpIn, OpNotIn:
		return 1, -1
	case OpBetween, OpNotBetween:
		return 2, 2
	default:
		return 1, 1
	}
}

// Model returns the model with the given name, or nil.
func (p *Project) Model(name string) *Model {
	for _, m := range p.Models {
		if m.Name == name {
			return m
		}
	}
	return nil
}

// Dimension returns the dimension with the given name, or nil.
func (m *Model) Dimension(name string) *Dimension {
	for _, d := range m.Dimensions {
		if d.Name == name {
			return d
		}
	}
	return nil
}

// Measure returns the measure with the given name, or nil.
func (m *Model) Measure(name string) *Measure {
	for _, x := range m.Measures {
		if x.Name == name {
			return x
		}
	}
	return nil
}

// Metric returns the metric with the given name, or nil.
func (m *Model) Metric(name string) *Metric {
	for _, x := range m.Metrics {
		if x.Name == name {
			return x
		}
	}
	return nil
}

// Segment returns the segment with the given name, or nil.
func (m *Model) Segment(name string) *Segment {
	for _, s := range m.Segments {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// SourceColumn returns the column a dimension reads, defaulting to its name.
func (d *Dimension) SourceColumn() string {
	if d.Column == "" && d.Expr == "" {
		return d.Name
	}
	return d.Column
}

// UsesRawSQL reports whether the model contains raw SQL (a SQL source or an
// expression), which needs the raw SQL permission to save.
func (m *Model) UsesRawSQL() bool {
	if m.SQL != "" {
		return true
	}
	for _, d := range m.Dimensions {
		if d != nil && d.Expr != "" {
			return true
		}
	}
	for _, x := range m.Measures {
		if x != nil && x.Expr != "" {
			return true
		}
	}
	return false
}
