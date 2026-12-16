// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dbt

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Options configure an import.
type Options struct {
	// DataSource is the Kpivia data source the models read from. Required.
	DataSource string
	// Schema overrides the schema of every table. Without it, tables keep
	// the schema from the manifest; YAML has none, so tables are unqualified.
	Schema string
	// Catalog qualifies every table with a database (catalog). The
	// manifest's database is not used, because it names dbt's connection,
	// which need not be Kpivia's.
	Catalog string
}

// Note is something the import skipped or assumed. Source points into the
// dbt project (file and entry, or manifest key).
type Note struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}

func (n Note) String() string { return n.Source + ": " + n.Message }

// Result is a converted project. Issues are Kpivia's validation of it,
// without a data source connection.
type Result struct {
	Project *semantic.Project
	Notes   []Note
	Issues  semantic.Issues
}

// ImportProject converts the semantic models and metrics of a dbt project
// directory. Both the current spec (semantic_model on models, entities and
// dimensions on columns) and the legacy semantic_models spec are read.
func ImportProject(fsys fs.FS, opts Options) (*Result, error) {
	if err := opts.check(); err != nil {
		return nil, err
	}
	pr, err := readProject(fsys)
	if err != nil {
		return nil, err
	}
	if len(pr.Models) == 0 {
		return nil, errors.New("the project has no semantic models")
	}
	return convert(pr, opts), nil
}

// ImportManifest converts the semantic models and metrics of a dbt
// manifest.json or semantic_manifest.json.
func ImportManifest(r io.Reader, opts Options) (*Result, error) {
	if err := opts.check(); err != nil {
		return nil, err
	}
	pr, err := readManifest(r)
	if err != nil {
		return nil, err
	}
	return convert(pr, opts), nil
}

func (o Options) check() error {
	if o.DataSource == "" {
		return errors.New("a data source is required")
	}
	for _, s := range []string{o.Schema, o.Catalog} {
		if s != "" {
			if err := semantic.CheckIdent(s, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

type loc struct {
	model *semantic.Model
	name  string
}

type converter struct {
	opts  Options
	out   *semantic.Project
	notes []Note
	src   map[*semantic.Model]*semModel
	// assumed marks dimensions whose type dbt did not declare.
	assumed map[*semantic.Dimension]bool
	owners  map[string]loc // entity name -> model and key column
	// calcs maps a dbt metric (or measure) name to the Kpivia measure or
	// metric that implements it.
	calcs    map[string]loc
	measures map[string]loc // dbt measure name -> Kpivia measure
	skipped  map[string]bool
}

func convert(pr *project, opts Options) *Result {
	c := &converter{
		opts:     opts,
		out:      &semantic.Project{Version: semantic.CurrentVersion},
		src:      map[*semantic.Model]*semModel{},
		assumed:  map[*semantic.Dimension]bool{},
		owners:   map[string]loc{},
		calcs:    map[string]loc{},
		measures: map[string]loc{},
		skipped:  map[string]bool{},
	}
	for _, sm := range pr.Models {
		c.model(sm)
	}
	for _, m := range c.out.Models {
		c.joins(m)
	}
	c.metrics(pr.Metrics)
	return &Result{
		Project: c.out,
		Notes:   c.notes,
		Issues:  semantic.Validate(c.out, semantic.ValidateOptions{}),
	}
}

func (c *converter) note(src, format string, args ...any) {
	c.notes = append(c.notes, Note{Source: src, Message: fmt.Sprintf(format, args...)})
}

var invalidName = regexp.MustCompile(`[^a-z0-9_]+`)

// kname turns a dbt name into a Kpivia name, or "" if it cannot.
func kname(s string) string {
	n := strings.Trim(invalidName.ReplaceAllString(strings.ToLower(s), "_"), "_")
	if !semantic.ValidName(n) {
		return ""
	}
	return n
}

func (c *converter) model(sm *semModel) {
	name := kname(sm.Name)
	switch {
	case name == "":
		c.note(sm.where, "skipped: %q is not a usable model name", sm.Name)
		return
	case c.out.Model(name) != nil:
		c.note(sm.where, "skipped: a semantic model named %q was already imported", name)
		return
	case sm.Table == "":
		c.note(sm.where, "skipped: the dbt model it reads is not known (use ref('name'))")
		return
	}
	m := &semantic.Model{
		Name:        name,
		Label:       sm.Label,
		Description: sm.Description,
		DataSource:  c.opts.DataSource,
		Table:       &semantic.TableRef{Catalog: c.opts.Catalog, Schema: sm.Schema, Name: sm.Table},
		Tags:        []string{"dbt"},
	}
	if c.opts.Schema != "" {
		m.Table.Schema = c.opts.Schema
	}
	c.src[m] = sm
	used := map[string]bool{}
	take := func(n string) bool {
		if used[n] {
			return false
		}
		used[n] = true
		return true
	}

	for _, e := range sm.Entities {
		col, ok := plainColumn(e.Expr)
		switch e.Type {
		case "primary", "unique", "natural":
			if !ok {
				c.note(sm.where, "entity %q: key expression %q is not a column; joins to it are not created", e.Name, e.Expr)
				continue
			}
			if e.Type == "primary" {
				m.PrimaryKey = []string{col}
			}
			prev, dup := c.owners[e.Name]
			prevPK := dup && slices.Equal(prev.model.PrimaryKey, []string{prev.name})
			switch {
			case !dup, e.Type == "primary" && !prevPK:
				c.owners[e.Name] = loc{model: m, name: col}
			case e.Type == "primary":
				c.note(sm.where, "entity %q is also the primary key of %q; joins use %q", e.Name, prev.model.Name, prev.model.Name)
			}
		case "foreign":
		default:
			c.note(sm.where, "entity %q: unknown type %q", e.Name, e.Type)
		}
	}

	for _, d := range sm.Dimensions {
		dn := kname(d.Name)
		if dn == "" || !take(dn) {
			c.note(sm.where, "dimension %q skipped: the name is not usable or is taken", d.Name)
			continue
		}
		kd := &semantic.Dimension{Name: dn, Label: d.Label, Description: d.Description}
		switch d.Type {
		case "time":
			kd.Type = semantic.TypeTimestamp
			if d.DataType != "" {
				if t := dataType(d.DataType); t.Temporal() {
					kd.Type = t
				}
			}
			kd.TimeGrains = grainsFrom(d.Granularity, kd.Type)
		case "categorical", "":
			kd.Type = semantic.TypeString
			if d.DataType != "" {
				kd.Type = dataType(d.DataType)
			} else {
				c.assumed[kd] = true
			}
		default:
			c.note(sm.where, "dimension %q skipped: unknown type %q", d.Name, d.Type)
			continue
		}
		if err := setSource(d.Expr, dn, &kd.Column, &kd.Expr); err != nil {
			c.note(sm.where, "dimension %q skipped: %v", d.Name, err)
			used[dn] = false
			continue
		}
		m.Dimensions = append(m.Dimensions, kd)
	}

	for _, x := range sm.Measures {
		mn := kname(x.Name)
		if mn == "" || !take(mn) {
			c.note(sm.where, "measure %q skipped: the name is not usable or is taken", x.Name)
			continue
		}
		km, err := convertMeasure(mn, x)
		if err != nil {
			c.note(sm.where, "measure %q skipped: %v", x.Name, err)
			c.skipped[x.Name] = true
			used[mn] = false
			continue
		}
		m.Measures = append(m.Measures, km)
		c.measures[x.Name] = loc{model: m, name: mn}
	}
	c.out.Models = append(c.out.Models, m)
}

// setSource sets a column or a converted expression.
func setSource(expr, name string, column, kexpr *string) error {
	if col, ok := plainColumn(expr); ok {
		if col != name {
			*column = col
		}
		return nil
	}
	e, err := convertExpr(expr)
	if err != nil {
		return err
	}
	*kexpr = e
	return nil
}

func convertMeasure(name string, x measure) (*semantic.Measure, error) {
	if x.NonAdditive {
		return nil, errors.New("semi-additive measures (non_additive_dimension) are not supported")
	}
	km := &semantic.Measure{Name: name, Label: x.Label, Description: x.Description}
	expr := strings.TrimSpace(x.Expr)
	switch x.Agg {
	case "sum":
		km.Agg = semantic.AggSum
		if expr == "1" {
			km.Agg = semantic.AggCount
			return km, nil
		}
	case "count":
		km.Agg = semantic.AggCount
		if expr == "1" || expr == "*" {
			return km, nil
		}
	case "count_distinct":
		km.Agg = semantic.AggCountDistinct
	case "average", "avg":
		km.Agg = semantic.AggAvg
	case "min", "max", "median":
		km.Agg = semantic.AggFunc(x.Agg)
	case "sum_boolean":
		km.Agg = semantic.AggSum
		e, err := convertExpr(expr)
		if err != nil {
			return nil, err
		}
		km.Expr = "CASE WHEN " + e + " THEN 1 ELSE 0 END"
		return km, nil
	case "percentile":
		if x.Percentile != 0.5 || x.Discrete {
			return nil, fmt.Errorf("percentile %v is not supported (only the continuous median)", x.Percentile)
		}
		km.Agg = semantic.AggMedian
	default:
		return nil, fmt.Errorf("aggregation %q is not supported", x.Agg)
	}
	if err := setSource(expr, name, &km.Column, &km.Expr); err != nil {
		return nil, err
	}
	if km.Column == "" && km.Expr == "" {
		km.Column = name
	}
	return km, nil
}

func (c *converter) joins(m *semantic.Model) {
	sm := c.src[m]
	for _, e := range sm.Entities {
		var rel semantic.Relationship
		switch e.Type {
		case "foreign":
			rel = semantic.ManyToOne
		case "unique", "natural":
			rel = semantic.OneToOne
		default:
			continue
		}
		owner, ok := c.owners[e.Name]
		if !ok {
			if e.Type == "foreign" {
				c.note(sm.where, "entity %q: no semantic model has it as a key, so no join was created", e.Name)
			}
			continue
		}
		if owner.model == m {
			continue
		}
		col, ok := plainColumn(e.Expr)
		if !ok {
			c.note(sm.where, "entity %q: key expression %q is not a column; no join was created", e.Name, e.Expr)
			continue
		}
		if slices.ContainsFunc(m.Joins, func(j *semantic.Join) bool { return j.Model == owner.model.Name }) {
			c.note(sm.where, "entity %q: %q is already joined through another entity", e.Name, owner.model.Name)
			continue
		}
		// One join per pair of models: the other side may already join here.
		if slices.ContainsFunc(owner.model.Joins, func(j *semantic.Join) bool { return j.Model == m.Name }) {
			continue
		}
		m.Joins = append(m.Joins, &semantic.Join{
			Model:        owner.model.Name,
			Relationship: rel,
			On:           []semantic.JoinKey{{From: col, To: owner.name}},
		})
	}
}

func (c *converter) metrics(ms []*metric) {
	seen := map[string]bool{}
	var pending []*metric
	for _, x := range ms {
		if seen[x.Name] {
			c.note(x.where, "skipped: metric %q is defined twice", x.Name)
			continue
		}
		seen[x.Name] = true
		if x.Type == "simple" {
			c.simple(x)
		} else {
			pending = append(pending, x)
		}
	}
	// Measures that no metric exposes stay available for calculations but
	// are hidden, as MetricFlow does not offer them either.
	for name, l := range c.measures {
		if _, ok := c.calcs[name]; !ok {
			l.model.Measure(l.name).Hidden = true
		}
	}
	// Calculated metrics may depend on each other: resolve in passes.
	for len(pending) > 0 {
		var next []*metric
		for _, x := range pending {
			if done, wait := c.calc(x); !done && wait {
				next = append(next, x)
			}
		}
		if len(next) == len(pending) {
			for _, x := range next {
				c.note(x.where, "metric %q skipped: it references metrics that were not imported (%s)", x.Name, strings.Join(c.missing(x), ", "))
			}
			return
		}
		pending = next
	}
}

func (c *converter) missing(x *metric) []string {
	var out []string
	for _, in := range c.inputs(x) {
		if _, ok := c.calcs[in.Name]; !ok {
			out = append(out, in.Name)
		}
	}
	return out
}

func (c *converter) inputs(x *metric) []input {
	switch x.Type {
	case "ratio":
		return []input{x.Numerator, x.Denominator}
	case "derived":
		return x.Inputs
	}
	return nil
}

// simple maps a simple metric to a measure: the measure itself when the
// metric has its name, otherwise a copy with the metric's filter.
func (c *converter) simple(x *metric) {
	base, ok := c.measures[x.Measure.Name]
	if !ok {
		if !c.skipped[x.Measure.Name] || x.Owner == "" {
			c.note(x.where, "metric %q skipped: measure %q was not imported", x.Name, x.Measure.Name)
		}
		return
	}
	src := base.model.Measure(base.name)
	name := kname(x.Name)
	filters, err := c.filters(base.model, append(slices.Clone(x.Filter), x.Measure.Filter...))
	if err != nil {
		c.note(x.where, "metric %q skipped: %v", x.Name, err)
		if name == base.name && len(x.Filter)+len(x.Measure.Filter) > 0 && x.Owner != "" {
			// The measure was made for this metric (current spec):
			// without its filter it would mean something else.
			base.model.Measures = slices.DeleteFunc(base.model.Measures, func(m *semantic.Measure) bool { return m == src })
			delete(c.measures, x.Measure.Name)
		}
		return
	}
	if name == base.name {
		src.Filters = append(src.Filters, filters...)
		if x.Label != "" {
			src.Label = x.Label
		}
		if x.Description != "" {
			src.Description = x.Description
		}
		c.calcs[x.Name] = base
		return
	}
	if name == "" || fieldTaken(base.model, name) {
		c.note(x.where, "metric %q skipped: the name is not usable or is taken in %q", x.Name, base.model.Name)
		return
	}
	cp := *src
	cp.Name, cp.Label, cp.Description, cp.Hidden = name, x.Label, x.Description, false
	cp.Filters = append(slices.Clone(src.Filters), filters...)
	base.model.Measures = append(base.model.Measures, &cp)
	c.calcs[x.Name] = loc{model: base.model, name: name}
}

// calc converts a ratio, derived or cumulative metric. It reports whether
// it is done, and if not whether it waits for other metrics.
func (c *converter) calc(x *metric) (done, wait bool) {
	skip := func(format string, args ...any) (bool, bool) {
		c.note(x.where, "metric %q skipped: "+format, append([]any{x.Name}, args...)...)
		return false, false
	}
	if len(x.Filter) > 0 {
		return skip("filters on %s metrics are not supported", x.Type)
	}
	name := kname(x.Name)
	if name == "" {
		return skip("the name is not usable")
	}
	var host *semantic.Model
	km := &semantic.Metric{Name: name, Label: x.Label, Description: x.Description}
	switch x.Type {
	case "ratio", "derived":
		ins := c.inputs(x)
		var locs []loc
		for _, in := range ins {
			switch {
			case in.ToGrain:
				return skip("offset_to_grain is not supported")
			case in.BadOffset != "":
				return skip("offset_window %q is not supported", in.BadOffset)
			case in.OffsetCount > 0 && x.Type != "derived":
				return skip("offsets are only supported in derived metrics")
			case len(in.Filter) > 0:
				return skip("filters on input metrics are not supported")
			}
			l, ok := c.calcs[in.Name]
			if !ok {
				return false, true
			}
			locs = append(locs, l)
		}
		// An offset input becomes a hidden period-over-period metric that
		// returns the earlier period's value.
		for i, in := range ins {
			if in.OffsetCount == 0 {
				continue
			}
			l, err := c.previous(locs[i], in)
			if err != nil {
				return skip("%v", err)
			}
			locs[i] = l
		}
		if len(locs) == 0 {
			return skip("it has no input metrics")
		}
		host = c.host(locs)
		if host == nil {
			return skip("its inputs are in models that are not joined")
		}
		if x.Type == "ratio" {
			km.Type = semantic.MetricRatio
			km.Numerator, km.Denominator = ref(host, locs[0]), ref(host, locs[1])
			break
		}
		km.Type = semantic.MetricDerived
		refs := map[string]string{}
		for i, in := range ins {
			key := in.Name
			if in.Alias != "" {
				key = in.Alias
			}
			refs[key] = ref(host, locs[i])
		}
		e, err := derivedExpr(x.Expr, refs)
		if err != nil {
			return skip("%v", err)
		}
		km.Expr = e
	case "cumulative":
		if x.Window || x.GrainToDate {
			return skip("windows and grain_to_date are not supported; only all-time running totals are")
		}
		l, ok := c.calcs[x.Measure.Name]
		if !ok {
			l, ok = c.measures[x.Measure.Name]
		}
		if !ok {
			return false, true
		}
		if len(x.Measure.Filter) > 0 {
			return skip("filters on the input are not supported")
		}
		host = l.model
		td := kname(c.src[host].AggTime)
		if td == "" || host.Dimension(td) == nil {
			return skip("model %q has no agg_time_dimension", host.Name)
		}
		km.Type, km.Measure, km.TimeDimension = semantic.MetricCumulative, l.name, td
	case "conversion":
		return skip("conversion metrics are not supported")
	default:
		return skip("unknown metric type %q", x.Type)
	}
	if fieldTaken(host, name) {
		return skip("the name is taken in %q", host.Name)
	}
	host.Metrics = append(host.Metrics, km)
	c.calcs[x.Name] = loc{model: host, name: name}
	return true, false
}

// previous returns a hidden period-over-period metric with the value of
// measure l OffsetCount periods earlier, creating it if needed.
func (c *converter) previous(l loc, in input) (loc, error) {
	ms := l.model.Measure(l.name)
	if ms == nil {
		return loc{}, fmt.Errorf("offset_window on %q needs a simple metric", in.Name)
	}
	td := kname(c.src[l.model].AggTime)
	if td == "" || l.model.Dimension(td) == nil {
		return loc{}, fmt.Errorf("model %q has no agg_time_dimension for offset_window", l.model.Name)
	}
	name := fmt.Sprintf("%s_%d_%s_ago", l.name, in.OffsetCount, in.OffsetGrain)
	if len(name) > 63 || !semantic.ValidName(name) {
		return loc{}, fmt.Errorf("offset_window on %q: name %q is too long", in.Name, name)
	}
	if x := l.model.Metric(name); x != nil {
		return loc{model: l.model, name: name}, nil
	}
	if fieldTaken(l.model, name) {
		return loc{}, fmt.Errorf("offset_window on %q: name %q is taken", in.Name, name)
	}
	l.model.Metrics = append(l.model.Metrics, &semantic.Metric{
		Name:          name,
		Description:   fmt.Sprintf("%s %d %s earlier (from a dbt offset_window).", l.name, in.OffsetCount, in.OffsetGrain),
		Type:          semantic.MetricPeriodOverPeriod,
		Measure:       l.name,
		TimeDimension: td,
		Grain:         semantic.TimeGrain(in.OffsetGrain),
		Offset:        in.OffsetCount,
		Comparison:    semantic.ComparisonPrevious,
		Hidden:        true,
	})
	return loc{model: l.model, name: name}, nil
}

// host picks the model a calculation lives in: the first input's model from
// which every other input is reachable along joins.
func (c *converter) host(locs []loc) *semantic.Model {
	for _, cand := range locs {
		ok := true
		for _, l := range locs {
			if !c.reachable(cand.model, l.model) {
				ok = false
				break
			}
		}
		if ok {
			return cand.model
		}
	}
	return nil
}

func (c *converter) reachable(from, to *semantic.Model) bool {
	seen := map[string]bool{from.Name: true}
	queue := []string{from.Name}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == to.Name {
			return true
		}
		for _, m := range c.out.Models {
			for _, j := range m.Joins {
				var n string
				switch cur {
				case m.Name:
					n = j.Model
				case j.Model:
					n = m.Name
				}
				if n != "" && !seen[n] {
					seen[n] = true
					queue = append(queue, n)
				}
			}
		}
	}
	return false
}

func ref(host *semantic.Model, l loc) string {
	if l.model == host {
		return l.name
	}
	return l.model.Name + "." + l.name
}

func fieldTaken(m *semantic.Model, name string) bool {
	return m.Dimension(name) != nil || m.Measure(name) != nil || m.Metric(name) != nil || m.Segment(name) != nil
}

// derivedExpr rewrites a MetricFlow derived expression into Kpivia's
// arithmetic language: input names become ${references}; only numbers,
// + - * / and parentheses may remain.
func derivedExpr(expr string, refs map[string]string) (string, error) {
	toks, err := tokenise(expr)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, t := range toks {
		switch t.kind {
		case tokIdent:
			r, ok := refs[t.text]
			if !ok {
				return "", fmt.Errorf("expression %q: %q is not an input metric (only arithmetic is supported)", expr, t.text)
			}
			b.WriteString("${" + r + "}")
		case tokNumber, tokSpace:
			b.WriteString(t.text)
		case tokPunct:
			if !strings.Contains("+-*/()", t.text) || len(t.text) != 1 {
				return "", fmt.Errorf("expression %q: %q is not supported (only + - * / and parentheses)", expr, t.text)
			}
			b.WriteString(t.text)
		default:
			return "", fmt.Errorf("expression %q is not supported", expr)
		}
	}
	return strings.TrimSpace(b.String()), nil
}

// filters converts metric filters into measure filters, relative to host.
func (c *converter) filters(host *semantic.Model, wheres []string) ([]*semantic.Filter, error) {
	var out []*semantic.Filter
	for _, w := range wheres {
		conds, err := parseWhere(w)
		if err != nil {
			return nil, err
		}
		for _, cond := range conds {
			owner, dim := host, ""
			if cond.Dimension == "metric_time" {
				dim = kname(c.src[host].AggTime)
			} else {
				o, ok := c.owners[cond.Entity]
				if !ok {
					return nil, fmt.Errorf("filter: no semantic model has entity %q as a key", cond.Entity)
				}
				owner, dim = o.model, kname(cond.Dimension)
			}
			if dim == "" || owner.Dimension(dim) == nil {
				return nil, fmt.Errorf("filter: model %q has no dimension %q", owner.Name, cond.Dimension)
			}
			if owner != host && !c.reachable(host, owner) {
				return nil, fmt.Errorf("filter: model %q is not joined to %q", owner.Name, host.Name)
			}
			c.inferType(owner.Dimension(dim), cond.Values)
			out = append(out, &semantic.Filter{Dimension: ref(host, loc{model: owner, name: dim}), Op: cond.Op, Values: cond.Values})
		}
	}
	return out, nil
}

// inferType gives a dimension without a declared type the type of the
// literals a filter compares it with: dbt columns rarely declare data_type,
// and comparing a string dimension with true or 20 would not compile.
func (c *converter) inferType(d *semantic.Dimension, vals []any) {
	if !c.assumed[d] || len(vals) == 0 {
		return
	}
	var t semantic.DataType
	switch vals[0].(type) {
	case bool:
		t = semantic.TypeBoolean
	case int64, float64:
		t = semantic.TypeDecimal
	default:
		return
	}
	d.Type = t
	delete(c.assumed, d)
}

var grainOrder = []semantic.TimeGrain{semantic.GrainSecond, semantic.GrainMinute, semantic.GrainHour, semantic.GrainDay, semantic.GrainWeek, semantic.GrainMonth, semantic.GrainQuarter, semantic.GrainYear}

func grainIndex(g string) int {
	return slices.Index(grainOrder, semantic.TimeGrain(strings.ToLower(g)))
}

// grainsFrom lists the grains from the dimension's granularity upwards.
func grainsFrom(g string, t semantic.DataType) []semantic.TimeGrain {
	i := grainIndex(g)
	if i < 0 {
		return nil
	}
	if t == semantic.TypeDate && i < grainIndex("day") {
		i = grainIndex("day")
	}
	return slices.Clone(grainOrder[i:])
}

// dataType maps a warehouse type name to a Kpivia type.
func dataType(s string) semantic.DataType {
	t := strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexByte(t, '('); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	switch {
	case t == "date":
		return semantic.TypeDate
	case strings.Contains(t, "timestamptz") || strings.Contains(t, "with time zone") || t == "timestamp_tz" || t == "datetimeoffset":
		return semantic.TypeTimestampTZ
	case strings.HasPrefix(t, "timestamp") || strings.HasPrefix(t, "datetime"):
		return semantic.TypeTimestamp
	case strings.HasPrefix(t, "bool"):
		return semantic.TypeBoolean
	case strings.Contains(t, "int"):
		return semantic.TypeInteger
	case strings.HasPrefix(t, "numeric") || strings.HasPrefix(t, "decimal") || t == "number" || t == "money":
		return semantic.TypeDecimal
	case strings.HasPrefix(t, "float") || strings.HasPrefix(t, "double") || t == "real":
		return semantic.TypeFloat
	case strings.HasPrefix(t, "json") || t == "variant":
		return semantic.TypeJSON
	}
	return semantic.TypeString
}
