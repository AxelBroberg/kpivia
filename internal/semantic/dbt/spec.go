// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dbt

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// The importer reads three inputs (a dbt project's YAML in the current
// spec, YAML in the legacy semantic_models spec, and manifest.json) into one
// intermediate form, then converts that to Kpivia models. Inputs are decoded
// into generic maps first, because the three disagree on nesting and on
// whether a field is a string or an object.

// semModel is a MetricFlow semantic model.
type semModel struct {
	Name        string
	Label       string
	Description string
	Schema      string
	Database    string
	Table       string
	AggTime     string
	Entities    []entity
	Dimensions  []dimension
	Measures    []measure
	// CreateMetric lists measures with create_metric: true (legacy YAML).
	CreateMetric []string
	// where is the file (or manifest key) the model came from.
	where string
}

type entity struct {
	Name string
	Type string // primary, unique, foreign, natural
	Expr string
}

type dimension struct {
	Name        string
	Label       string
	Description string
	Type        string // categorical or time
	Expr        string
	Granularity string
	DataType    string
}

type measure struct {
	Name        string
	Label       string
	Description string
	Agg         string
	Expr        string
	Percentile  float64
	Discrete    bool
	NonAdditive bool
}

// metric is a MetricFlow metric. Owner is the semantic model the metric was
// declared in (current spec), or empty.
type metric struct {
	Name        string
	Label       string
	Description string
	Type        string
	Owner       string
	Measure     input
	Numerator   input
	Denominator input
	Expr        string
	Inputs      []input
	Window      bool
	GrainToDate bool
	Filter      []string
	where       string
}

// input is a reference to a measure or metric from another metric.
type input struct {
	Name   string
	Alias  string
	Filter []string
	// OffsetCount periods of OffsetGrain earlier (offset_window); zero
	// without an offset. ToGrain marks offset_to_grain, which has no
	// Kpivia equivalent.
	OffsetCount int
	OffsetGrain string
	ToGrain     bool
	BadOffset   string
}

type project struct {
	Models  []*semModel
	Metrics []*metric
}

// Accessors over decoded YAML/JSON. They tolerate missing keys and wrong
// types; the converter reports what it cannot use.

func get(m map[string]any, key string) any {
	if m == nil {
		return nil
	}
	return m[key]
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func listOf(v any) []any {
	l, _ := v.([]any)
	return l
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case bool:
		return strconv.FormatBool(x)
	case int, int64, uint64, float64:
		return fmt.Sprint(x)
	default:
		return ""
	}
}

func sget(m map[string]any, key string) string { return str(get(m, key)) }

func mget(m map[string]any, key string) map[string]any { return mapOf(get(m, key)) }

func lget(m map[string]any, key string) []any { return listOf(get(m, key)) }

func boolOf(v any) bool {
	b, _ := v.(bool)
	return b
}

func floatOf(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	}
	return 0
}

// present reports whether a value is set to something other than null, an
// empty string or an empty collection.
func present(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(x) != ""
	case map[string]any:
		return len(x) > 0
	case []any:
		return len(x) > 0
	}
	return true
}

// whereFilters reads a metric filter: a string, a list of strings, or the
// manifest's {where_filters: [{where_sql_template: ...}]}.
func whereFilters(v any) []string {
	var out []string
	switch x := v.(type) {
	case string:
		if s := strings.TrimSpace(x); s != "" {
			out = append(out, s)
		}
	case []any:
		for _, e := range x {
			out = append(out, whereFilters(e)...)
		}
	case map[string]any:
		if s := sget(x, "where_sql_template"); s != "" {
			out = append(out, s)
		}
		for _, e := range lget(x, "where_filters") {
			out = append(out, whereFilters(e)...)
		}
	}
	return out
}

// inputOf reads a metric input: a name, or an object with name, alias,
// filter and offsets.
func inputOf(v any) input {
	if s, ok := v.(string); ok {
		return input{Name: strings.TrimSpace(s)}
	}
	m := mapOf(v)
	in := input{
		Name:    sget(m, "name"),
		Alias:   sget(m, "alias"),
		Filter:  whereFilters(get(m, "filter")),
		ToGrain: present(get(m, "offset_to_grain")),
	}
	switch w := get(m, "offset_window").(type) {
	case nil:
	case string:
		// "1 month", "2 weeks" or "month".
		f := strings.Fields(strings.ToLower(w))
		switch len(f) {
		case 1:
			in.OffsetCount, in.OffsetGrain = 1, f[0]
		case 2:
			n, err := strconv.Atoi(f[0])
			if err != nil {
				in.BadOffset = w
			}
			in.OffsetCount, in.OffsetGrain = n, f[1]
		default:
			in.BadOffset = w
		}
	case map[string]any:
		in.OffsetCount, in.OffsetGrain = int(floatOf(get(w, "count"))), strings.ToLower(sget(w, "granularity"))
	default:
		in.BadOffset = fmt.Sprint(w)
	}
	in.OffsetGrain = strings.TrimSuffix(in.OffsetGrain, "s")
	if in.BadOffset == "" && present(get(m, "offset_window")) && (in.OffsetCount < 1 || !slices.Contains(grainOrder, semantic.TimeGrain(in.OffsetGrain))) {
		in.BadOffset = fmt.Sprint(get(m, "offset_window"))
	}
	return in
}

// refName extracts the model name from ref('name'), ref("name") or
// ref('package', 'name').
func refName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "{{")
	s = strings.TrimSuffix(s, "}}")
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "ref(") || !strings.HasSuffix(s, ")") {
		return ""
	}
	args := strings.Split(s[len("ref("):len(s)-1], ",")
	last := strings.TrimSpace(args[len(args)-1])
	if eq := strings.Index(last, "="); eq >= 0 { // ref('x', v=1)
		if len(args) < 2 {
			return ""
		}
		last = strings.TrimSpace(args[len(args)-2])
	}
	return strings.Trim(last, `'"`)
}

// legacyModel reads a semantic model in the legacy YAML spec or the
// manifest (which share field names).
func legacyModel(m map[string]any, where string) *semModel {
	sm := &semModel{
		Name:        sget(m, "name"),
		Label:       sget(m, "label"),
		Description: sget(m, "description"),
		AggTime:     sget(mget(m, "defaults"), "agg_time_dimension"),
		where:       where,
	}
	if rel := mget(m, "node_relation"); rel != nil {
		sm.Table = sget(rel, "alias")
		sm.Schema = sget(rel, "schema_name")
		sm.Database = sget(rel, "database")
	} else {
		sm.Table = refName(sget(m, "model"))
	}
	for _, e := range lget(m, "entities") {
		em := mapOf(e)
		en := entity{Name: sget(em, "name"), Type: sget(em, "type"), Expr: sget(em, "expr")}
		if en.Expr == "" {
			en.Expr = en.Name
		}
		sm.Entities = append(sm.Entities, en)
	}
	for _, d := range lget(m, "dimensions") {
		dm := mapOf(d)
		dim := dimension{
			Name:        sget(dm, "name"),
			Label:       sget(dm, "label"),
			Description: sget(dm, "description"),
			Type:        strings.ToLower(sget(dm, "type")),
			Expr:        sget(dm, "expr"),
			Granularity: strings.ToLower(sget(mget(dm, "type_params"), "time_granularity")),
		}
		if dim.Expr == "" {
			dim.Expr = dim.Name
		}
		sm.Dimensions = append(sm.Dimensions, dim)
	}
	for _, x := range lget(m, "measures") {
		xm := mapOf(x)
		ms := measure{
			Name:        sget(xm, "name"),
			Label:       sget(xm, "label"),
			Description: sget(xm, "description"),
			Agg:         strings.ToLower(sget(xm, "agg")),
			Expr:        sget(xm, "expr"),
			Percentile:  floatOf(get(mget(xm, "agg_params"), "percentile")),
			Discrete:    boolOf(get(mget(xm, "agg_params"), "use_discrete_percentile")),
			NonAdditive: present(get(xm, "non_additive_dimension")),
		}
		if ms.Expr == "" {
			ms.Expr = ms.Name
		}
		sm.Measures = append(sm.Measures, ms)
		if boolOf(get(xm, "create_metric")) {
			sm.CreateMetric = append(sm.CreateMetric, ms.Name)
		}
	}
	return sm
}

// metricOf reads a metric in any of the three formats. The legacy spec and
// the manifest nest parameters under type_params; the current spec puts
// them on the metric itself.
func metricOf(m map[string]any, owner, where string) *metric {
	tp := mget(m, "type_params")
	if tp == nil {
		tp = m
	}
	cp := mget(tp, "cumulative_type_params")
	x := &metric{
		Name:        sget(m, "name"),
		Label:       sget(m, "label"),
		Description: sget(m, "description"),
		Type:        strings.ToLower(sget(m, "type")),
		Owner:       owner,
		Expr:        sget(tp, "expr"),
		Filter:      whereFilters(get(m, "filter")),
		Window:      present(get(tp, "window")) || present(get(cp, "window")),
		GrainToDate: present(get(tp, "grain_to_date")) || present(get(cp, "grain_to_date")),
		where:       where,
	}
	if v := get(tp, "measure"); present(v) {
		x.Measure = inputOf(v)
	} else if v := get(tp, "input_metric"); present(v) {
		x.Measure = inputOf(v)
	}
	if v := get(tp, "numerator"); present(v) {
		x.Numerator = inputOf(v)
	}
	if v := get(tp, "denominator"); present(v) {
		x.Denominator = inputOf(v)
	}
	ins := lget(tp, "metrics")
	if ins == nil {
		ins = lget(tp, "input_metrics")
	}
	for _, v := range ins {
		x.Inputs = append(x.Inputs, inputOf(v))
	}
	return x
}
