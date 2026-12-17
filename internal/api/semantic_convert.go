// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Request bodies are mapped field by field into the semantic types, so that
// a change to either side breaks the build instead of silently dropping a
// field.

func val[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func list[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}

func mapList[In, Out any](in *[]In, f func(In) (Out, error)) ([]Out, error) {
	if in == nil {
		return nil, nil
	}
	out := make([]Out, 0, len(*in))
	for _, x := range *in {
		y, err := f(x)
		if err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, nil
}

func castList[In ~string, Out ~string](in *[]In) []Out {
	if in == nil {
		return nil
	}
	out := make([]Out, 0, len(*in))
	for _, x := range *in {
		out = append(out, Out(x))
	}
	return out
}

// values decodes filter values, keeping numbers exact (json.Number).
func values(in *[]gen.SemanticValue) ([]any, error) {
	if in == nil {
		return nil, nil
	}
	out := make([]any, 0, len(*in))
	for _, raw := range *in {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, &badRequestError{msg: "invalid filter value: " + err.Error()}
		}
		if _, err := dec.Token(); !errors.Is(err, io.EOF) {
			return nil, &badRequestError{msg: "invalid filter value"}
		}
		switch v.(type) {
		case string, json.Number, bool:
		default:
			return nil, &badRequestError{msg: "filter values must be strings, numbers or booleans"}
		}
		out = append(out, v)
	}
	return out, nil
}

func modelFromAPI(in *gen.SemanticModelDefinition) (*semantic.Model, error) {
	if in == nil {
		return nil, &badRequestError{msg: "a model definition is required"}
	}
	m := &semantic.Model{
		Name:        in.Name,
		Label:       val(in.Label),
		Description: val(in.Description),
		DataSource:  in.DataSource,
		SQL:         val(in.Sql),
		PrimaryKey:  list(in.PrimaryKey),
		Owner:       val(in.Owner),
		Certified:   val(in.Certified),
		Deprecated:  val(in.Deprecated),
		Tags:        list(in.Tags),
	}
	if in.Table != nil {
		m.Table = &semantic.TableRef{Catalog: val(in.Table.Catalog), Schema: val(in.Table.Schema), Name: in.Table.Name}
	}
	var err error
	if m.Dimensions, err = mapList(in.Dimensions, dimensionFromAPI); err != nil {
		return nil, err
	}
	if m.Measures, err = mapList(in.Measures, measureFromAPI); err != nil {
		return nil, err
	}
	if m.Metrics, err = mapList(in.Metrics, metricFromAPI); err != nil {
		return nil, err
	}
	if m.Joins, err = mapList(in.Joins, joinFromAPI); err != nil {
		return nil, err
	}
	if m.Segments, err = mapList(in.Segments, segmentFromAPI); err != nil {
		return nil, err
	}
	if m.Parameters, err = mapList(in.Parameters, parameterFromAPI); err != nil {
		return nil, err
	}
	return m, nil
}

func parameterFromAPI(x gen.SemanticParameter) (*semantic.Parameter, error) {
	out := &semantic.Parameter{
		Name: x.Name, Label: val(x.Label), Description: val(x.Description), Type: semantic.ParameterType(x.Type), Default: x.Default,
	}
	if x.Min != nil {
		v := *x.Min
		out.Min = &v
	}
	if x.Max != nil {
		v := *x.Max
		out.Max = &v
	}
	return out, nil
}

func dimensionFromAPI(d gen.SemanticDimension) (*semantic.Dimension, error) {
	return &semantic.Dimension{
		Name:        d.Name,
		Label:       val(d.Label),
		Description: val(d.Description),
		Type:        semantic.DataType(d.Type),
		Column:      val(d.Column),
		Expr:        val(d.Expr),
		TimeGrains:  castList[gen.SemanticTimeGrain, semantic.TimeGrain](d.TimeGrains),
		Format:      val(d.Format),
		Hidden:      val(d.Hidden),
		Deprecated:  val(d.Deprecated),
		PII:         semantic.PIIKind(val(d.Pii)),
	}, nil
}

func filterFromAPI(f gen.SemanticFilter) (*semantic.Filter, error) {
	vs, err := values(f.Values)
	if err != nil {
		return nil, err
	}
	return &semantic.Filter{Dimension: f.Dimension, Op: semantic.FilterOp(f.Op), Values: vs}, nil
}

func measureFromAPI(x gen.SemanticMeasure) (*semantic.Measure, error) {
	fs, err := mapList(x.Filters, filterFromAPI)
	if err != nil {
		return nil, err
	}
	return &semantic.Measure{
		Name:        x.Name,
		Label:       val(x.Label),
		Description: val(x.Description),
		Agg:         semantic.AggFunc(x.Agg),
		Column:      val(x.Column),
		Expr:        val(x.Expr),
		Filters:     fs,
		Format:      val(x.Format),
		Hidden:      val(x.Hidden),
		Deprecated:  val(x.Deprecated),
	}, nil
}

func metricFromAPI(x gen.SemanticMetric) (*semantic.Metric, error) {
	return &semantic.Metric{
		Name:          x.Name,
		Label:         val(x.Label),
		Description:   val(x.Description),
		Type:          semantic.MetricType(x.Type),
		Numerator:     val(x.Numerator),
		Denominator:   val(x.Denominator),
		Expr:          val(x.Expr),
		Measure:       val(x.Measure),
		TimeDimension: val(x.TimeDimension),
		Grain:         semantic.TimeGrain(val(x.Grain)),
		Offset:        int(val(x.Offset)),
		Comparison:    semantic.Comparison(val(x.Comparison)),
		Format:        val(x.Format),
		Hidden:        val(x.Hidden),
		Deprecated:    val(x.Deprecated),
	}, nil
}

func joinFromAPI(j gen.SemanticJoin) (*semantic.Join, error) {
	out := &semantic.Join{
		Model:        j.Model,
		Relationship: semantic.Relationship(j.Relationship),
		Type:         semantic.JoinType(val(j.Type)),
	}
	for _, k := range j.On {
		out.On = append(out.On, semantic.JoinKey{From: k.From, To: k.To})
	}
	return out, nil
}

func segmentFromAPI(s gen.SemanticSegment) (*semantic.Segment, error) {
	fs, err := mapList(&s.Filters, filterFromAPI)
	if err != nil {
		return nil, err
	}
	return &semantic.Segment{Name: s.Name, Label: val(s.Label), Description: val(s.Description), Filters: fs}, nil
}

func queryFromAPI(in gen.SemanticQuery) (*semantic.Query, error) {
	q := &semantic.Query{
		Measures: list(in.Measures),
		Segments: list(in.Segments),
		Limit:    val(in.Limit),
		Offset:   val(in.Offset),
		TimeZone: val(in.TimeZone),
		Distinct: val(in.Distinct),
	}
	if in.Where != nil {
		w, err := filterNodeFromAPI(*in.Where, 1)
		if err != nil {
			return nil, err
		}
		q.Where = w
	}
	if in.Parameters != nil {
		q.Parameters = make(map[string]any, len(*in.Parameters))
		for k, v := range *in.Parameters {
			q.Parameters[k] = v
		}
	}
	for _, d := range list(in.Dimensions) {
		q.Dimensions = append(q.Dimensions, semantic.QueryDim{Field: d.Field, Grain: semantic.TimeGrain(val(d.Grain))})
	}
	for _, f := range list(in.Filters) {
		vs, err := values(f.Values)
		if err != nil {
			return nil, err
		}
		q.Filters = append(q.Filters, &semantic.QueryFilter{Field: f.Field, Op: semantic.FilterOp(f.Op), Values: vs})
	}
	for _, s := range list(in.Sort) {
		q.Sort = append(q.Sort, semantic.QuerySort{Field: s.Field, Grain: semantic.TimeGrain(val(s.Grain)), Desc: val(s.Desc)})
	}
	return q, nil
}

// filterNodeFromAPI converts a filter tree. Group depth is bounded here too,
// so a hostile document cannot make the conversion recurse deeply; the
// compiler checks the limits again.
func filterNodeFromAPI(in gen.SemanticFilterNode, depth int) (*semantic.QueryFilter, error) {
	out := &semantic.QueryFilter{Field: val(in.Field), Op: semantic.FilterOp(in.Op)}
	vs, err := values(in.Values)
	if err != nil {
		return nil, err
	}
	out.Values = vs
	if !out.IsGroup() {
		return out, nil
	}
	if depth > semantic.MaxFilterDepth {
		return nil, &badRequestError{msg: fmt.Sprintf("filter groups nest at most %d levels", semantic.MaxFilterDepth)}
	}
	for _, k := range list(in.Filters) {
		n, err := filterNodeFromAPI(k, depth+1)
		if err != nil {
			return nil, err
		}
		out.Filters = append(out.Filters, n)
	}
	return out, nil
}

func policiesFromAPI(in gen.DataPolicyDefinition) (*semantic.PolicySet, error) {
	ps := &semantic.PolicySet{}
	for _, r := range list(in.RowPolicies) {
		rp := &semantic.RowPolicy{
			Name:         r.Name,
			Description:  val(r.Description),
			Model:        r.Model,
			Groups:       list(r.Groups),
			ExemptGroups: list(r.ExemptGroups),
		}
		for i, f := range r.Filters {
			vs, err := values(f.Values)
			if err != nil {
				return nil, fmt.Errorf("row policy %q filter %d: %w", r.Name, i, err)
			}
			rp.Filters = append(rp.Filters, &semantic.PolicyFilter{
				Dimension:     f.Dimension,
				Op:            semantic.FilterOp(f.Op),
				Values:        vs,
				UserAttribute: val(f.UserAttribute),
			})
		}
		ps.Rows = append(ps.Rows, rp)
	}
	for _, c := range list(in.ColumnPolicies) {
		ps.Columns = append(ps.Columns, &semantic.ColumnPolicy{
			Name:         c.Name,
			Description:  val(c.Description),
			Model:        val(c.Model),
			Dimensions:   list(c.Dimensions),
			PII:          castList[gen.SemanticPIIKind, semantic.PIIKind](c.Pii),
			Action:       semantic.ColumnAction(c.Action),
			Groups:       list(c.Groups),
			ExemptGroups: list(c.ExemptGroups),
		})
	}
	return ps, nil
}
