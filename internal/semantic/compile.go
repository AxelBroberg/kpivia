// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Validate IANA zones even on hosts without tzdata.
	"unicode"
)

// ErrInvalidQuery is wrapped by every error caused by the query itself
// (as opposed to the dialect or the model).
var ErrInvalidQuery = errors.New("semantic: invalid query")

func queryErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidQuery, fmt.Sprintf(format, args...))
}

// Compile turns q into SQL for dialect d. The project must be valid (see
// Validate).
//
// Every value in q becomes a bound parameter and every identifier is quoted
// by d, so the SQL text depends only on the project, the dialect and the
// shape of q, never on its values.
//
// Measures are aggregated per model: each model with requested measures gets
// its own subquery rooted at that model. When a join can multiply that
// model's rows (one-to-many from its side), its rows are first deduplicated
// on the model's primary key, so sums, counts and averages are not inflated
// (fan-out protection). Several subqueries are combined by joining each to
// the set of all dimension combinations with NULL-safe equality.
func Compile(p *Project, d Dialect, q *Query, opts CompileOptions) (*Compiled, error) {
	c := &compiler{p: p, d: d, q: q, opts: opts}
	if err := c.checkParameters(); err != nil {
		return nil, err
	}
	sql, err := c.compile()
	if err != nil {
		return nil, err
	}
	out := &Compiled{Columns: c.columns, DataSource: c.dataSource}
	out.SQL, out.Args, err = c.bind(sql)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type compiler struct {
	p    *Project
	d    Dialect
	q    *Query
	opts CompileOptions

	guard *policyGuard
	// grouped holds the dimensions made from measures the query groups by.
	grouped    map[string]*Dimension
	args       []any
	columns    []OutputColumn
	dataSource string
}

func (c *compiler) param(v any) string {
	c.args = append(c.args, v)
	return ParamMarker(len(c.args) - 1)
}

func (c *compiler) bind(sql string) (string, []any, error) {
	out, args, err := BindParams(c.d, sql, c.args)
	if err != nil {
		return "", nil, err
	}
	if limit := c.d.Capabilities().MaxParameters; len(args) > limit {
		return "", nil, queryErr("the query needs %d parameters; %s allows %d", len(args), c.d.Name(), limit)
	}
	return out, args, nil
}

// field is a resolved "model.field" reference.
type field struct {
	model  *Model
	dim    *Dimension
	meas   *Measure
	metric *Metric
	name   string // "model.field"
}

func (c *compiler) resolve(ref string) (field, error) {
	mod, name, ok := strings.Cut(ref, ".")
	if !ok {
		return field{}, queryErr("field %q must be qualified as model.field", ref)
	}
	m := c.p.Model(mod)
	if m == nil {
		return field{}, queryErr("unknown model %q%s", mod, suggest(mod, c.modelNames()))
	}
	f := field{model: m, name: ref, dim: m.Dimension(name), meas: m.Measure(name), metric: m.Metric(name)}
	if f.dim == nil && f.meas == nil && f.metric == nil {
		var names []string
		for _, d := range m.Dimensions {
			names = append(names, d.Name)
		}
		for _, x := range m.Measures {
			names = append(names, x.Name)
		}
		for _, x := range m.Metrics {
			names = append(names, x.Name)
		}
		return field{}, queryErr("unknown field %q in model %q%s", name, mod, suggest(name, names))
	}
	return f, nil
}

func (c *compiler) modelNames() []string {
	var out []string
	for _, m := range c.p.Models {
		out = append(out, m.Name)
	}
	return out
}

// asDimension lets a query group by the column a measure adds up, so that a
// year or a code that a model holds as a measure can be used as a dimension
// without editing the model. Only sum, avg and median of one plain column
// qualify: their column is known to hold numbers.
func (c *compiler) asDimension(f field) (field, error) {
	x := f.meas
	if x == nil || x.Column == "" || x.Expr != "" || len(x.Filters) > 0 ||
		(x.Agg != AggSum && x.Agg != AggAvg && x.Agg != AggMedian) {
		return field{}, queryErr("%q is a calculation and cannot be used as a dimension; list it under measures", f.name)
	}
	// A protected column stays protected however it is read.
	if g := c.guard; g != nil {
		if _, ok := g.colsByMd[f.model][x.Column]; ok {
			return field{}, fmt.Errorf("%w: grouping by %q, which reads a protected column", ErrPolicyDenied, f.name)
		}
	}
	typ := TypeDecimal
	for _, d := range f.model.Dimensions {
		if d.Expr == "" && d.SourceColumn() == x.Column && d.Type.Numeric() {
			typ = d.Type
			break
		}
	}
	dim := &Dimension{Name: x.Name, Label: x.Label, Type: typ, Column: x.Column, Format: x.Format}
	if c.grouped == nil {
		c.grouped = map[string]*Dimension{}
	}
	c.grouped[f.name] = dim
	return field{model: f.model, name: f.name, dim: dim}, nil
}

// selDim is a requested dimension with its grain and output alias.
type selDim struct {
	f      field
	grain  TimeGrain
	alias  string
	masked bool // a column policy masks it
}

// rowFilter is a dimension filter, owned by the model that declares the dimension.
type rowFilter struct {
	f      field
	op     FilterOp
	values []any
	// kids are the members of a group: op is OpAnd or OpOr and f is unset.
	kids []rowFilter
}

func (r rowFilter) isGroup() bool { return r.op == OpAnd || r.op == OpOr }

// eachRowLeaf calls fn for every condition of the filters, inside groups too.
func eachRowLeaf(fs []rowFilter, fn func(rowFilter)) {
	for _, f := range fs {
		if f.isGroup() {
			eachRowLeaf(f.kids, fn)
			continue
		}
		fn(f)
	}
}

// filterSplit is the result of resolving a filter tree: conditions on rows
// (WHERE, before aggregation) and conditions on measures (after it), each
// list ANDed with the other and with the row policies.
type filterSplit struct {
	rows    []rowFilter
	results []*QueryFilter
}

// splitFilter resolves one filter or group. An AND group splits freely into a
// row part and a result part. An OR group cannot, because a row condition and
// a condition on an aggregate are evaluated at different stages: it must be
// all on dimensions or all on measures.
func (c *compiler) splitFilter(qf *QueryFilter, depth int, seen map[string]bool, nodes *int) (filterSplit, error) {
	if qf == nil {
		return filterSplit{}, queryErr("empty filter")
	}
	if *nodes++; *nodes > MaxFilterNodes {
		return filterSplit{}, queryErr("a query has at most %d filters and groups", MaxFilterNodes)
	}
	if !qf.IsGroup() {
		if len(qf.Filters) > 0 {
			return filterSplit{}, queryErr("filter on %q: only an and or or group has filters", qf.Field)
		}
		f, err := c.resolve(qf.Field)
		if err != nil {
			return filterSplit{}, err
		}
		// A measure the query groups by is filtered like any dimension.
		if d := c.grouped[f.name]; d != nil {
			f = field{model: f.model, name: f.name, dim: d}
		}
		vals, err := checkFilter(qf.Field, f, qf.Op, qf.Values)
		if err != nil {
			return filterSplit{}, err
		}
		if f.dim == nil {
			if !seen[qf.Field] {
				return filterSplit{}, queryErr("filter on measure %q requires selecting it", qf.Field)
			}
			return filterSplit{results: []*QueryFilter{{Field: qf.Field, Op: qf.Op, Values: vals}}}, nil
		}
		if err := c.guard.checkFilterDim(f); err != nil {
			return filterSplit{}, err
		}
		return filterSplit{rows: []rowFilter{{f: f, op: qf.Op, values: vals}}}, nil
	}
	if depth > MaxFilterDepth {
		return filterSplit{}, queryErr("filter groups nest at most %d levels", MaxFilterDepth)
	}
	if qf.Field != "" || len(qf.Values) > 0 {
		return filterSplit{}, queryErr("a %s group takes filters, not a field or values", qf.Op)
	}
	if len(qf.Filters) == 0 {
		return filterSplit{}, queryErr("a %s group needs at least one filter", qf.Op)
	}
	var kids []filterSplit
	for _, k := range qf.Filters {
		sp, err := c.splitFilter(k, depth+1, seen, nodes)
		if err != nil {
			return filterSplit{}, err
		}
		kids = append(kids, sp)
	}
	if qf.Op == OpAnd {
		var out filterSplit
		for _, sp := range kids {
			out.rows = append(out.rows, sp.rows...)
			out.results = append(out.results, sp.results...)
		}
		return out, nil
	}
	var rows []rowFilter
	var results []*QueryFilter
	for _, sp := range kids {
		switch {
		case len(sp.rows) > 0 && len(sp.results) > 0:
			return filterSplit{}, queryErr("an or group cannot mix filters on dimensions and on measures")
		case len(sp.rows) == 1:
			rows = append(rows, sp.rows[0])
		case len(sp.rows) > 1:
			rows = append(rows, rowFilter{op: OpAnd, kids: sp.rows})
		case len(sp.results) == 1:
			results = append(results, sp.results[0])
		default:
			results = append(results, &QueryFilter{Op: OpAnd, Filters: sp.results})
		}
	}
	switch {
	case len(rows) > 0 && len(results) > 0:
		return filterSplit{}, queryErr("an or group cannot mix filters on dimensions and on measures")
	case len(rows) > 0:
		return filterSplit{rows: []rowFilter{{op: OpOr, kids: rows}}}, nil
	}
	return filterSplit{results: []*QueryFilter{{Op: OpOr, Filters: results}}}, nil
}

func (c *compiler) compile() (string, error) {
	q := c.q
	if len(q.Measures) == 0 && len(q.Dimensions) == 0 {
		return "", queryErr("select at least one measure or dimension")
	}
	if q.Distinct && len(q.Measures) > 0 {
		return "", queryErr("distinct applies to queries with dimensions only; a query with measures already groups its rows")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return "", queryErr("limit and offset must not be negative")
	}
	maxRows := c.opts.MaxRows
	if maxRows <= 0 {
		maxRows = DefaultMaxRows
	}
	limit := q.Limit
	if limit == 0 || limit > maxRows {
		limit = maxRows
	}

	tz := q.TimeZone
	if tz == "" {
		tz = "UTC"
	}
	if _, err := time.LoadLocation(tz); err != nil || tz == "Local" {
		return "", queryErr("unknown time zone %q", q.TimeZone)
	}
	var err error
	if c.guard, err = newPolicyGuard(c.p, c.opts.Policies, c.opts.Principal); err != nil {
		return "", err
	}

	// Resolve selected dimensions.
	var dims []selDim
	seen := map[string]bool{}
	for _, qd := range q.Dimensions {
		f, err := c.resolve(qd.Field)
		if err != nil {
			return "", err
		}
		if f.dim == nil {
			if f, err = c.asDimension(f); err != nil {
				return "", err
			}
		}
		if qd.Grain != "" {
			if err := checkGrain(f.dim, qd.Grain); err != nil {
				return "", err
			}
		}
		key := qd.Field + "|" + string(qd.Grain)
		if seen[key] {
			return "", queryErr("dimension %q is selected twice", qd.Field)
		}
		seen[key] = true
		masked := false
		switch c.guard.dimAction(f.dim) {
		case ColumnDeny:
			return "", fmt.Errorf("%w: selecting %q", ErrPolicyDenied, qd.Field)
		case ColumnMask:
			masked = true
		}
		dims = append(dims, selDim{f: f, grain: qd.Grain, masked: masked})
	}
	// Resolve selected measures and metrics.
	var selected []field
	for _, ref := range q.Measures {
		f, err := c.resolve(ref)
		if err != nil {
			return "", err
		}
		if f.dim != nil {
			return "", queryErr("%q is a dimension; list it under dimensions", ref)
		}
		if c.grouped[ref] != nil {
			return "", queryErr("%q is selected both as a dimension and as a measure", ref)
		}
		if seen[ref] {
			return "", queryErr("measure %q is selected twice", ref)
		}
		seen[ref] = true
		selected = append(selected, f)
	}
	// Expand metrics into the base measures (and shifted "previous period"
	// measures) they need.
	var base []field
	var prevs []prevReq
	for _, f := range selected {
		if err := c.expand(f, dims, &base, &prevs, 0); err != nil {
			return "", err
		}
	}
	for _, f := range base {
		if err := c.checkMeasure(f); err != nil {
			return "", err
		}
	}
	for _, pr := range prevs {
		if err := c.checkMeasure(pr.measure); err != nil {
			return "", err
		}
	}
	// Filters: dimension filters apply to rows, measure filters to results.
	var rowFilters []rowFilter
	var resultFilters []*QueryFilter
	nodes := 0
	for _, qf := range q.Filters {
		sp, err := c.splitFilter(qf, 1, seen, &nodes)
		if err != nil {
			return "", err
		}
		rowFilters = append(rowFilters, sp.rows...)
		resultFilters = append(resultFilters, sp.results...)
	}
	if q.Where != nil {
		if !q.Where.IsGroup() {
			return "", queryErr("where must be an and or or group")
		}
		sp, err := c.splitFilter(q.Where, 1, seen, &nodes)
		if err != nil {
			return "", err
		}
		rowFilters = append(rowFilters, sp.rows...)
		resultFilters = append(resultFilters, sp.results...)
	}
	for _, ref := range q.Segments {
		mod, name, ok := strings.Cut(ref, ".")
		m := c.p.Model(mod)
		if !ok || m == nil || m.Segment(name) == nil {
			return "", queryErr("unknown segment %q", ref)
		}
		for _, sf := range m.Segment(name).Filters {
			f, err := c.resolveIn(m, sf.Dimension)
			if err != nil {
				return "", err
			}
			vals, err := checkFilter(sf.Dimension, f, sf.Op, sf.Values)
			if err != nil {
				return "", err
			}
			if err := c.guard.checkFilterDim(f); err != nil {
				return "", fmt.Errorf("segment %q: %w", ref, err)
			}
			rowFilters = append(rowFilters, rowFilter{f: f, op: sf.Op, values: vals})
		}
	}

	// Data source: every referenced model must read the same one.
	refs := map[*Model]bool{}
	for _, x := range dims {
		refs[x.f.model] = true
	}
	for _, x := range base {
		refs[x.model] = true
	}
	for _, x := range prevs {
		refs[x.measure.model] = true
	}
	eachRowLeaf(rowFilters, func(x rowFilter) { refs[x.f.model] = true })
	for m := range refs {
		if c.dataSource == "" {
			c.dataSource = m.DataSource
		} else if m.DataSource != c.dataSource {
			return "", queryErr("the query mixes data sources %q and %q", c.dataSource, m.DataSource)
		}
	}

	// Output columns and aliases.
	used := map[string]bool{}
	alias := func(name string) string {
		a := name
		if len(a) > c.d.Capabilities().MaxIdentifierLength || used[a] {
			a = "c" + strconv.Itoa(len(used))
		}
		used[a] = true
		return a
	}
	for i := range dims {
		name := dims[i].f.name
		if dims[i].grain != "" {
			name += "__" + string(dims[i].grain)
		}
		dims[i].alias = alias(name)
		c.columns = append(c.columns, OutputColumn{Name: dims[i].alias, Field: dims[i].f.name, Grain: dims[i].grain, Kind: "dimension", Type: dims[i].f.dim.Type})
	}
	measAlias := map[string]string{} // selected measures and metrics
	for _, f := range selected {
		a := alias(f.name)
		measAlias[f.name] = a
		kind, typ := "metric", DataType("")
		if f.meas != nil {
			kind, typ = "measure", measureType(f.model, f.meas)
		} else {
			typ = c.metricType(f)
		}
		c.columns = append(c.columns, OutputColumn{Name: a, Field: f.name, Kind: kind, Type: typ})
	}
	baseAlias := map[string]string{}
	for i, f := range base {
		if a, ok := measAlias[f.name]; ok {
			baseAlias[f.name] = a
		} else {
			baseAlias[f.name] = alias("_m" + strconv.Itoa(i))
		}
	}
	for i := range prevs {
		prevs[i].alias = alias("_p" + strconv.Itoa(i))
	}

	// Build the inner query: one aggregated subquery per measure model
	// (plus one per shifted measure), or a plain grouping when there are no
	// measures.
	var subs []subq
	var order []*Model
	byModel := map[*Model][]field{}
	for _, f := range base {
		if _, ok := byModel[f.model]; !ok {
			order = append(order, f.model)
		}
		byModel[f.model] = append(byModel[f.model], f)
	}
	if len(order) == 0 && len(prevs) == 0 {
		sql, err := c.subquery(dims[0].f.model, dims, nil, rowFilters, baseAlias, tz, nil)
		if err != nil {
			return "", err
		}
		subs = append(subs, subq{sql: sql})
	}
	for _, m := range order {
		sql, err := c.subquery(m, dims, byModel[m], rowFilters, baseAlias, tz, nil)
		if err != nil {
			return "", err
		}
		var cols []string
		for _, f := range byModel[m] {
			cols = append(cols, baseAlias[f.name])
		}
		subs = append(subs, subq{sql: sql, cols: cols})
	}
	for i := range prevs {
		pr := &prevs[i]
		sql, err := c.subquery(pr.measure.model, dims, []field{pr.measure}, rowFilters, map[string]string{pr.measure.name: pr.alias}, tz, pr)
		if err != nil {
			return "", err
		}
		subs = append(subs, subq{sql: sql, cols: []string{pr.alias}, prev: true})
	}

	qa := c.qi("q")
	inner, with, err := c.combine(subs, dims)
	if err != nil {
		return "", err
	}

	// Metrics are computed over the aggregated rows, in a middle layer.
	if len(prevs) > 0 || slices.ContainsFunc(selected, func(f field) bool { return f.metric != nil }) {
		var sel []string
		for _, x := range dims {
			sel = append(sel, qa+"."+c.qi(x.alias))
		}
		for _, f := range selected {
			e, err := c.renderCalc(f, qa, dims, baseAlias, prevs, 0)
			if err != nil {
				return "", err
			}
			sel = append(sel, e+" AS "+c.qi(measAlias[f.name]))
		}
		inner = "SELECT " + strings.Join(sel, ", ") + " FROM (" + inner + ") " + qa
	}

	// Outer query: result filters, sort and paging on output aliases.
	var cols []string
	for _, oc := range c.columns {
		cols = append(cols, qa+"."+c.qi(oc.Name))
	}
	from := "(" + inner + ") " + qa
	if q.Distinct {
		// DISTINCT sits in its own derived table: ORDER BY may use
		// expressions that are not in the select list (SQL Server rejects
		// that next to SELECT DISTINCT).
		from = "(SELECT DISTINCT " + strings.Join(cols, ", ") + " FROM " + from + ") " + qa
	}
	sql := with + "SELECT " + strings.Join(cols, ", ") + " FROM " + from
	if len(resultFilters) > 0 {
		var resCond func(rf *QueryFilter) (string, error)
		resCond = func(rf *QueryFilter) (string, error) {
			if rf.IsGroup() {
				parts := make([]string, len(rf.Filters))
				for i, k := range rf.Filters {
					cond, err := resCond(k)
					if err != nil {
						return "", err
					}
					parts[i] = "(" + cond + ")"
				}
				return "(" + strings.Join(parts, " "+strings.ToUpper(string(rf.Op))+" ") + ")", nil
			}
			return c.condition(qa+"."+c.qi(measAlias[rf.Field]), rf.Op, rf.Values)
		}
		var conds []string
		for _, rf := range resultFilters {
			cond, err := resCond(rf)
			if err != nil {
				return "", err
			}
			conds = append(conds, cond)
		}
		sql += " WHERE " + strings.Join(conds, " AND ")
	}
	orderBy, err := c.orderBy(qa, dims, measAlias)
	if err != nil {
		return "", err
	}
	if orderBy != "" {
		sql += " ORDER BY " + orderBy
	}
	if lo := c.d.LimitOffset(limit, q.Offset); lo != "" {
		sql += " " + lo
	}
	return sql, nil
}

// subq is one aggregated subquery: dimension columns plus cols.
type subq struct {
	sql  string
	cols []string
	prev bool // shifted period: does not contribute dimension values
}

// combine merges subqueries. One subquery is used as is. Several become
// CTEs: the distinct dimension combinations of the current-period
// subqueries, left-joined to each subquery with NULL-safe equality.
func (c *compiler) combine(subs []subq, dims []selDim) (inner, with string, err error) {
	if len(subs) == 1 && !subs[0].prev {
		return subs[0].sql, "", nil
	}
	var ctes, keys, sel []string
	var ks []string
	for _, x := range dims {
		ks = append(ks, c.qi(x.alias))
	}
	for i, sub := range subs {
		name := c.qi("s" + strconv.Itoa(i))
		ctes = append(ctes, name+" AS ("+sub.sql+")")
		if len(ks) > 0 && !sub.prev {
			keys = append(keys, "SELECT "+strings.Join(ks, ", ")+" FROM "+name)
		}
	}
	if len(keys) == 0 && len(ks) > 0 {
		for i := range subs { // only shifted subqueries: use their keys
			keys = append(keys, "SELECT "+strings.Join(ks, ", ")+" FROM "+c.qi("s"+strconv.Itoa(i)))
		}
	}
	with = "WITH " + strings.Join(ctes, ", ") + " "
	kk := c.qi("k")
	for _, x := range dims {
		sel = append(sel, kk+"."+c.qi(x.alias)+" AS "+c.qi(x.alias))
	}
	for i, sub := range subs {
		for _, col := range sub.cols {
			sel = append(sel, c.qi("s"+strconv.Itoa(i))+"."+c.qi(col)+" AS "+c.qi(col))
		}
	}
	var from string
	if len(dims) == 0 {
		// Each subquery is a single aggregate row.
		var names []string
		for i := range subs {
			names = append(names, c.qi("s"+strconv.Itoa(i)))
		}
		from = strings.Join(names, " CROSS JOIN ")
	} else {
		// SELECT DISTINCT over UNION ALL: plain UNION needs an explicit
		// DISTINCT on ClickHouse, which SQL Server and SQLite reject.
		from = "(SELECT DISTINCT " + strings.Join(ks, ", ") + " FROM (" + strings.Join(keys, " UNION ALL ") + ") " + c.qi("ka") + ") " + kk
		for i := range subs {
			name := c.qi("s" + strconv.Itoa(i))
			var on []string
			for _, x := range dims {
				on = append(on, NullSafeEqual(c.d, kk+"."+c.qi(x.alias), name+"."+c.qi(x.alias)))
			}
			from += " LEFT JOIN " + name + " ON " + strings.Join(on, " AND ")
		}
	}
	return "SELECT " + strings.Join(sel, ", ") + " FROM " + from, with, nil
}

// prevReq is a measure aggregated over a period shifted forward by
// offset × grain, so that each row lines up with the period it is compared
// to.
type prevReq struct {
	measure field
	timeDim *Dimension
	grain   TimeGrain
	offset  int
	alias   string
}

func (p prevReq) key() string {
	return p.measure.name + "|" + p.timeDim.Name + "|" + string(p.grain) + "|" + strconv.Itoa(p.offset)
}

const maxMetricDepth = 32

// expand adds the base measures (and shifted measures) that f needs.
func (c *compiler) expand(f field, dims []selDim, base *[]field, prevs *[]prevReq, depth int) error {
	if depth > maxMetricDepth {
		return queryErr("metric %q nests too deeply or references itself", f.name)
	}
	addBase := func(g field) {
		if !slices.ContainsFunc(*base, func(b field) bool { return b.name == g.name }) {
			*base = append(*base, g)
		}
	}
	if f.meas != nil {
		addBase(f)
		return nil
	}
	x := f.metric
	switch x.Type {
	case MetricRatio, MetricDerived:
		deps, err := metricDeps(x)
		if err != nil {
			return fmt.Errorf("metric %q: %w", f.name, err)
		}
		for _, ref := range deps {
			g, err := c.resolveCalc(f.model, ref)
			if err != nil {
				return err
			}
			if err := c.expand(g, dims, base, prevs, depth+1); err != nil {
				return err
			}
		}
		return nil
	case MetricCumulative, MetricPeriodOverPeriod:
		g, err := c.resolveCalc(f.model, x.Measure)
		if err != nil || g.meas == nil {
			return queryErr("metric %q: measure %q not found", f.name, x.Measure)
		}
		td, err := c.timeDim(f, dims)
		if err != nil {
			return err
		}
		if x.Type == MetricCumulative {
			addBase(g)
			return nil
		}
		if td.grain != "" && x.Grain.Finer(td.grain) {
			return queryErr("metric %q compares %ss but the query groups %q by %s; choose a grain of %s or finer", f.name, x.Grain, td.f.name, td.grain, x.Grain)
		}
		if x.Comparison != ComparisonPrevious {
			addBase(g)
		}
		pr := prevReq{measure: g, timeDim: td.f.dim, grain: x.Grain, offset: max(x.Offset, 1)}
		if !slices.ContainsFunc(*prevs, func(p prevReq) bool { return p.key() == pr.key() }) {
			*prevs = append(*prevs, pr)
		}
		return nil
	}
	return queryErr("metric %q has unknown type %q", f.name, x.Type)
}

// timeDim returns the selected dimension a cumulative or period-over-period
// metric runs along.
func (c *compiler) timeDim(f field, dims []selDim) (selDim, error) {
	d := f.model.Dimension(f.metric.TimeDimension)
	for _, x := range dims {
		if x.f.dim == d && x.grain != "" {
			return x, nil
		}
	}
	return selDim{}, queryErr("metric %q needs the dimension %s.%s in the query, with a time grain", f.name, f.model.Name, f.metric.TimeDimension)
}

// resolveCalc resolves a measure or metric reference written in model m.
func (c *compiler) resolveCalc(m *Model, ref string) (field, error) {
	if !strings.Contains(ref, ".") {
		ref = m.Name + "." + ref
	}
	f, err := c.resolve(ref)
	if err != nil {
		return field{}, err
	}
	if f.dim != nil {
		return field{}, queryErr("%q is a dimension, not a measure or metric", ref)
	}
	return f, nil
}

// renderCalc renders a selected measure or metric over the aggregated rows
// (aliased qa).
func (c *compiler) renderCalc(f field, qa string, dims []selDim, baseAlias map[string]string, prevs []prevReq, depth int) (string, error) {
	if depth > maxMetricDepth {
		return "", queryErr("metric %q nests too deeply", f.name)
	}
	col := func(alias string) string { return qa + "." + c.qi(alias) }
	if f.meas != nil {
		return col(baseAlias[f.name]), nil
	}
	x := f.metric
	sub := func(ref string) (string, error) {
		g, err := c.resolveCalc(f.model, ref)
		if err != nil {
			return "", err
		}
		return c.renderCalc(g, qa, dims, baseAlias, prevs, depth+1)
	}
	switch x.Type {
	case MetricRatio:
		num, err := sub(x.Numerator)
		if err != nil {
			return "", err
		}
		den, err := sub(x.Denominator)
		if err != nil {
			return "", err
		}
		return c.d.SafeDivide(num, den), nil
	case MetricDerived:
		n, err := parseMetricExpr(x.Expr)
		if err != nil {
			return "", fmt.Errorf("metric %q: %w", f.name, err)
		}
		return renderExpr(n, c.d, sub, func(name string) (string, error) {
			v, err := c.paramValue(f.model, name)
			if err != nil {
				return "", err
			}
			return c.param(v), nil
		})
	case MetricCumulative:
		g, _ := c.resolveCalc(f.model, x.Measure)
		td, err := c.timeDim(f, dims)
		if err != nil {
			return "", err
		}
		agg, _ := cumulativeAgg(g.meas.Agg)
		a, err := c.d.Aggregate(agg, col(baseAlias[g.name]))
		if err != nil {
			return "", err
		}
		var part []string
		for _, d := range dims {
			if d.alias != td.alias {
				part = append(part, col(d.alias))
			}
		}
		over := "ORDER BY " + col(td.alias) + " ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW"
		if len(part) > 0 {
			over = "PARTITION BY " + strings.Join(part, ", ") + " " + over
		}
		return a + " OVER (" + over + ")", nil
	case MetricPeriodOverPeriod:
		g, _ := c.resolveCalc(f.model, x.Measure)
		td, err := c.timeDim(f, dims)
		if err != nil {
			return "", err
		}
		key := prevReq{measure: g, timeDim: td.f.dim, grain: x.Grain, offset: max(x.Offset, 1)}.key()
		i := slices.IndexFunc(prevs, func(p prevReq) bool { return p.key() == key })
		if i < 0 {
			return "", errors.New("semantic: internal error: missing previous period")
		}
		prev := col(prevs[i].alias)
		switch x.Comparison {
		case ComparisonPrevious:
			return prev, nil
		case ComparisonDifference:
			return "(" + col(baseAlias[g.name]) + " - " + prev + ")", nil
		default: // ratio: relative change
			return "(" + c.d.SafeDivide(col(baseAlias[g.name]), prev) + " - 1)", nil
		}
	}
	return "", queryErr("metric %q has unknown type %q", f.name, x.Type)
}

// paramValue returns the value of a model's what-if parameter for this
// query: the query's value, or the default.
func (c *compiler) paramValue(m *Model, name string) (float64, error) {
	x := m.Parameter(name)
	if x == nil {
		return 0, queryErr("model %q has no parameter %q", m.Name, name)
	}
	if v, ok := c.q.Parameters[m.Name+"."+name]; ok {
		f, err := x.Check(v)
		if err != nil {
			return 0, queryErr("%v", err)
		}
		return f, nil
	}
	return x.Default, nil
}

// checkParameters rejects parameters that no model declares, and values of
// the wrong type or range, even when no metric uses them.
func (c *compiler) checkParameters() error {
	for key, v := range c.q.Parameters {
		model, name, ok := strings.Cut(key, ".")
		var m *Model
		if ok {
			for _, x := range c.p.Models {
				if x != nil && x.Name == model {
					m = x
				}
			}
		}
		if m == nil || m.Parameter(name) == nil {
			return queryErr("unknown parameter %q; use model.name of a declared parameter", key)
		}
		if _, err := m.Parameter(name).Check(v); err != nil {
			return queryErr("%v", err)
		}
	}
	return nil
}

// metricType is the result type of a metric.
func (c *compiler) metricType(f field) DataType {
	x := f.metric
	switch x.Type {
	case MetricCumulative:
		if g, err := c.resolveCalc(f.model, x.Measure); err == nil && g.meas != nil {
			return measureType(g.model, g.meas)
		}
	case MetricPeriodOverPeriod:
		if x.Comparison == ComparisonPrevious || x.Comparison == ComparisonDifference {
			if g, err := c.resolveCalc(f.model, x.Measure); err == nil && g.meas != nil {
				return measureType(g.model, g.meas)
			}
		}
	}
	return TypeFloat
}

func (c *compiler) qi(name string) string {
	s, err := c.d.QuoteIdent(name)
	if err != nil {
		// Aliases and model names are validated before they reach here.
		panic(fmt.Sprintf("semantic: unquotable identifier %q: %v", name, err))
	}
	return s
}

// resolveIn resolves a dimension reference written inside model m: "dim" or
// "other_model.dim".
func (c *compiler) resolveIn(m *Model, ref string) (field, error) {
	if !strings.Contains(ref, ".") {
		ref = m.Name + "." + ref
	}
	f, err := c.resolve(ref)
	if err != nil {
		return field{}, err
	}
	if f.dim == nil {
		return field{}, queryErr("%q is not a dimension", ref)
	}
	return f, nil
}

func checkGrain(d *Dimension, g TimeGrain) error {
	if !d.Type.Temporal() {
		return queryErr("dimension %q is %s and has no time grains", d.Name, d.Type)
	}
	if !g.Valid() {
		return queryErr("unknown time grain %q%s", g, suggest(string(g), stringsOf(TimeGrains)))
	}
	if d.Type == TypeDate && g.Finer(GrainDay) {
		return queryErr("dimension %q is a date and has no %s grain", d.Name, g)
	}
	if len(d.TimeGrains) > 0 && !slices.Contains(d.TimeGrains, g) {
		return queryErr("dimension %q does not offer the %s grain; use one of %s", d.Name, g, joinQuoted(d.TimeGrains))
	}
	return nil
}

// checkFilter validates a filter and returns its values normalised for binding.
func checkFilter(ref string, f field, op FilterOp, values []any) ([]any, error) {
	if !slices.Contains(FilterOps, op) {
		return nil, queryErr("filter on %q: unknown operator %q", ref, op)
	}
	lo, hi := op.Arity()
	if len(values) < lo || (hi >= 0 && len(values) > hi) {
		return nil, queryErr("filter on %q: %s takes %s, got %d", ref, op, plural(lo, hi), len(values))
	}
	typ := TypeFloat
	if f.dim != nil {
		typ = f.dim.Type
	}
	switch op {
	case OpContains, OpNotContains, OpStartsWith, OpEndsWith:
		if typ != TypeString {
			return nil, queryErr("filter on %q: %s applies to strings, not %s", ref, op, typ)
		}
	case OpGt, OpGte, OpLt, OpLte, OpBetween, OpNotBetween:
		if typ == TypeBoolean || typ == TypeJSON {
			return nil, queryErr("filter on %q: %s does not apply to %s", ref, op, typ)
		}
	}
	out := make([]any, len(values))
	for i, v := range values {
		n, err := normaliseValue(v, typ)
		if err != nil {
			return nil, queryErr("filter on %q: value %d: %v", ref, i+1, err)
		}
		if (op == OpContains || op == OpNotContains || op == OpStartsWith || op == OpEndsWith) && !isString(n) {
			return nil, queryErr("filter on %q: %s needs a string value", ref, op)
		}
		out[i] = n
	}
	return out, nil
}

func isString(v any) bool { _, ok := v.(string); return ok }

const maxValueLen = 64 << 10

// normaliseValue converts a filter value to a type database drivers bind
// natively, checking it against the dimension type.
func normaliseValue(v any, typ DataType) (any, error) {
	var out any
	switch x := v.(type) {
	case string:
		if len(x) > maxValueLen {
			return nil, fmt.Errorf("longer than %d bytes", maxValueLen)
		}
		if strings.ContainsRune(x, 0) {
			return nil, errors.New("contains a NUL byte")
		}
		out = x
	case bool:
		out = x
	case int:
		out = int64(x)
	case int8:
		out = int64(x)
	case int16:
		out = int64(x)
	case int32:
		out = int64(x)
	case int64:
		out = x
	case uint8:
		out = int64(x)
	case uint16:
		out = int64(x)
	case uint32:
		out = int64(x)
	case uint, uint64:
		u := toUint64(x)
		if u > math.MaxInt64 {
			return nil, errors.New("integer out of range")
		}
		out = int64(u)
	case float32:
		out = float64(x)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, errors.New("not a finite number")
		}
		out = x
	case json.Number:
		if i, err := x.Int64(); err == nil {
			out = i
		} else if f, err := x.Float64(); err == nil && !math.IsInf(f, 0) {
			out = f
		} else {
			return nil, fmt.Errorf("invalid number %q", x.String())
		}
	default:
		return nil, errors.New("must be a string, number or boolean")
	}
	switch {
	case typ.Numeric():
		if _, ok := out.(string); ok {
			return nil, errors.New("expected a number")
		}
		if _, ok := out.(bool); ok {
			return nil, errors.New("expected a number")
		}
	case typ == TypeBoolean:
		if _, ok := out.(bool); !ok {
			return nil, errors.New("expected true or false")
		}
	case typ.Temporal():
		s, ok := out.(string)
		if !ok {
			return nil, errors.New("expected a date or timestamp string")
		}
		t, err := parseTemporal(s)
		if err != nil {
			return nil, err
		}
		out = t
	case typ == TypeString:
		if _, ok := out.(string); !ok {
			out = fmt.Sprint(out)
		}
	}
	return out, nil
}

func toUint64(v any) uint64 {
	switch x := v.(type) {
	case uint:
		return uint64(x)
	case uint64:
		return x
	}
	return 0
}

// parseTemporal accepts RFC 3339 timestamps and YYYY-MM-DD dates. Values
// without a zone are UTC.
func parseTemporal(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", time.DateOnly} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date or timestamp %q; use YYYY-MM-DD or RFC 3339", s)
}

func measureType(m *Model, x *Measure) DataType {
	switch x.Agg {
	case AggCount, AggCountDistinct:
		return TypeInteger
	case AggAvg, AggMedian:
		return TypeFloat
	}
	if x.Column != "" {
		for _, d := range m.Dimensions {
			if d.SourceColumn() == x.Column && d.Expr == "" {
				if x.Agg == AggSum && d.Type == TypeInteger {
					return TypeInteger
				}
				if d.Type.Numeric() || x.Agg != AggSum {
					return d.Type
				}
			}
		}
	}
	if x.Agg == AggSum {
		return TypeDecimal
	}
	return TypeUnknown
}

func (c *compiler) orderBy(qa string, dims []selDim, measAlias map[string]string) (string, error) {
	var terms []string
	sorted := map[string]bool{}
	add := func(alias string, desc bool, nulls NullsOrder) {
		if !sorted[alias] {
			sorted[alias] = true
			terms = append(terms, c.d.OrderBy(qa+"."+c.qi(alias), desc, nulls))
		}
	}
	for _, s := range c.q.Sort {
		a := ""
		if s.Grain == "" {
			a = measAlias[s.Field]
		}
		for _, x := range dims {
			if x.f.name == s.Field && x.grain == s.Grain {
				a = x.alias
			}
		}
		if a == "" {
			return "", queryErr("cannot sort by %q: it is not selected", s.Field)
		}
		add(a, s.Desc, nullsFor(s.Desc))
	}
	if len(terms) == 0 {
		// Deterministic default: time dimensions ascending, else the first
		// measure descending.
		for _, x := range dims {
			if x.f.dim.Type.Temporal() {
				add(x.alias, false, NullsLast)
			}
		}
		if len(terms) == 0 && len(c.q.Measures) > 0 {
			add(measAlias[c.q.Measures[0]], true, NullsLast)
		}
	}
	// Break ties on every dimension so paging is stable.
	for _, x := range dims {
		add(x.alias, false, NullsLast)
	}
	return strings.Join(terms, ", "), nil
}

func nullsFor(desc bool) NullsOrder {
	if desc {
		return NullsFirst
	}
	return NullsLast
}

// edge is a traversed join: from parent model to child model.
type edge struct {
	parent, child *Model
	join          *Join
	reversed      bool // the join is declared on child, pointing at parent
}

// fans reports whether following e from parent to child can multiply the
// parent's rows.
func (e edge) fans() bool {
	r := e.join.Relationship
	if e.reversed {
		return r == ManyToOne || r == ManyToMany
	}
	return r.Fans()
}

// joinTree finds the unique shortest join path from root to each target and
// returns the edges in traversal order.
func (c *compiler) joinTree(root *Model, targets []*Model) ([]edge, error) {
	type state struct {
		dist  int
		paths int
		via   edge
	}
	st := map[*Model]*state{root: {paths: 1}}
	queue := []*Model{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range c.edges(cur) {
			s, ok := st[e.child]
			switch {
			case !ok:
				st[e.child] = &state{dist: st[cur].dist + 1, paths: st[cur].paths, via: e}
				queue = append(queue, e.child)
			case s.dist == st[cur].dist+1:
				s.paths += st[cur].paths
			}
		}
	}
	need := map[*Model]bool{}
	for _, t := range targets {
		s, ok := st[t]
		if !ok {
			return nil, queryErr("model %q cannot be joined to %q", t.Name, root.Name)
		}
		if s.paths > 1 {
			return nil, queryErr("model %q can be joined to %q along %d equally short paths; the query is ambiguous", t.Name, root.Name, s.paths)
		}
		for m := t; m != root; m = st[m].via.parent {
			need[m] = true
		}
	}
	// Emit edges parent-first (by distance), deterministic by model order.
	var out []edge
	for d := 1; ; d++ {
		found := false
		for _, m := range c.p.Models {
			if s := st[m]; need[m] && s.dist == d {
				out = append(out, s.via)
				found = true
			}
		}
		if !found {
			return out, nil
		}
	}
}

// edges lists joins touching m, oriented away from m.
func (c *compiler) edges(m *Model) []edge {
	var out []edge
	for _, j := range m.Joins {
		if t := c.p.Model(j.Model); t != nil {
			out = append(out, edge{parent: m, child: t, join: j})
		}
	}
	for _, other := range c.p.Models {
		for _, j := range other.Joins {
			if j.Model == m.Name && other != m {
				out = append(out, edge{parent: m, child: other, join: j, reversed: true})
			}
		}
	}
	return out
}

func (c *compiler) source(m *Model) (string, error) {
	if m.SQL != "" {
		if err := checkRaw(m.SQL); err != nil {
			return "", fmt.Errorf("model %q: sql: %w", m.Name, err)
		}
		return "(" + m.SQL + ")", nil
	}
	if m.Table == nil {
		return "", fmt.Errorf("model %q has no source", m.Name)
	}
	return QuoteQualified(c.d, m.Table.Parts()...)
}

// checkRaw rejects raw SQL that could break the statement structure or
// collide with parameter markers. Validation already enforces this for
// stored models; the compiler re-checks because it is the enforcement point.
func checkRaw(s string) error {
	if strings.Contains(s, ";") || strings.Contains(s, "--") || strings.Contains(s, "/*") {
		return errors.New("raw SQL must not contain semicolons or comments")
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return errors.New("raw SQL must not contain control characters")
		}
	}
	return nil
}

// column renders a column of model m qualified with the model's alias.
func (c *compiler) column(m *Model, col string) (string, error) {
	q, err := c.d.QuoteIdent(col)
	if err != nil {
		return "", fmt.Errorf("model %q: %w", m.Name, err)
	}
	return c.qi(m.Name) + "." + q, nil
}

// dimExpr renders a dimension's expression (before time grains).
func (c *compiler) dimExpr(m *Model, d *Dimension) (string, error) {
	if d.Expr == "" {
		return c.column(m, d.SourceColumn())
	}
	return c.rawExpr(m, d.Expr)
}

func (c *compiler) rawExpr(m *Model, expr string) (string, error) {
	if err := checkRaw(expr); err != nil {
		return "", fmt.Errorf("model %q: expr: %w", m.Name, err)
	}
	var err error
	out := exprRefRE.ReplaceAllStringFunc(expr, func(ref string) string {
		col, cerr := c.column(m, ref[2:len(ref)-1])
		if cerr != nil && err == nil {
			err = cerr
		}
		return col
	})
	if err != nil {
		return "", err
	}
	if strings.Contains(out, "${") {
		return "", fmt.Errorf("model %q: expr: unterminated ${ reference", m.Name)
	}
	return "(" + out + ")", nil
}

// selectedDim renders a selected dimension with its grain. With shift, the
// local time is moved forward by the shift before truncation, so a value
// from an earlier period lands on the period it is compared to.
func (c *compiler) selectedDim(x selDim, tz string, shift *prevReq) (string, error) {
	e, err := c.dimExpr(x.f.model, x.f.dim)
	if err != nil {
		return "", err
	}
	if x.grain == "" {
		return e, nil
	}
	typ := x.f.dim.Type
	if typ == TypeTimestampTZ && tz != "UTC" {
		name := tz
		if n, ok := c.d.(TimeZoneNamer); ok {
			if name, err = n.TimeZoneName(tz); err != nil {
				return "", queryErr("time zone %q: %v", tz, err)
			}
		}
		e, err = c.d.ConvertTimeZone(e, typ, c.param(name))
		if errors.Is(err, ErrUnsupported) {
			return "", queryErr("%s cannot bucket times in zone %q; use UTC", c.d.Name(), tz)
		}
		if err != nil {
			return "", err
		}
		typ = TypeTimestamp
	}
	if shift != nil && shift.timeDim == x.f.dim {
		if typ == TypeTimestampTZ {
			typ = TypeTimestamp // AddInterval works on wall-clock times
		}
		if e, err = c.d.AddInterval(e, typ, shift.grain, shift.offset); err != nil {
			return "", err
		}
	}
	return c.d.TruncateTime(e, typ, x.grain)
}

// maskedDim renders a masked dimension: always NULL, with the type the
// dimension would have, so every dialect can group, sort and combine it.
// The branch is never taken, so no value of the column is returned.
func maskedDim(e string) string {
	return "CASE WHEN 1 = 0 THEN " + e + " END"
}

// subquery aggregates the measures of model root (or, with no measures,
// groups the dimensions) and returns SQL with one column per output column.
func (c *compiler) subquery(root *Model, dims []selDim, ms []field, filters []rowFilter, measAlias map[string]string, tz string, shift *prevReq) (string, error) {
	// Models this subquery needs: dimension and filter owners, plus models
	// referenced by the measures' own filters.
	var targets []*Model
	add := func(m *Model) {
		if m != root && !slices.Contains(targets, m) {
			targets = append(targets, m)
		}
	}
	for _, x := range dims {
		add(x.f.model)
	}
	eachRowLeaf(filters, func(f rowFilter) { add(f.f.model) })
	type measFilter struct {
		f      field
		op     FilterOp
		values []any
	}
	mfs := map[string][]measFilter{}
	for _, f := range ms {
		for _, mf := range f.meas.Filters {
			ff, err := c.resolveIn(root, mf.Dimension)
			if err != nil {
				return "", err
			}
			vals, err := checkFilter(mf.Dimension, ff, mf.Op, mf.Values)
			if err != nil {
				return "", err
			}
			mfs[f.name] = append(mfs[f.name], measFilter{ff, mf.Op, vals})
			add(ff.model)
		}
	}
	// Row policies of every model taking part, including models joined
	// only to reach policy filters (whose own policies apply too).
	var policies []policyCond
	for i := 0; i <= len(targets); i++ {
		m := root
		if i > 0 {
			m = targets[i-1]
		}
		for _, rp := range c.guard.rowPolicies(m) {
			for _, pf := range rp.Filters {
				ff, err := c.resolveIn(m, pf.Dimension)
				if err != nil || ff.dim == nil {
					return "", fmt.Errorf("%w: row policy %q: unknown dimension %q", ErrPolicyDenied, rp.Name, pf.Dimension)
				}
				policies = append(policies, policyCond{policy: rp, filter: pf, f: ff})
				add(ff.model)
			}
		}
	}
	tree, err := c.joinTree(root, targets)
	if err != nil {
		return "", err
	}
	fanned := false
	for _, e := range tree {
		if e.fans() {
			fanned = true
		}
	}

	// FROM ... JOIN ...
	src, err := c.source(root)
	if err != nil {
		return "", err
	}
	from := src + " " + c.qi(root.Name)
	for _, e := range tree {
		src, err := c.source(e.child)
		if err != nil {
			return "", err
		}
		kind := "LEFT JOIN"
		if e.join.Type == JoinInner {
			kind = "INNER JOIN"
		}
		var on []string
		for _, k := range e.join.On {
			pc, cc := k.From, k.To
			if e.reversed {
				pc, cc = k.To, k.From
			}
			l, err := c.column(e.parent, pc)
			if err != nil {
				return "", err
			}
			r, err := c.column(e.child, cc)
			if err != nil {
				return "", err
			}
			on = append(on, l+" = "+r)
		}
		from += " " + kind + " " + src + " " + c.qi(e.child.Name) + " ON " + strings.Join(on, " AND ")
	}

	// WHERE: row policies first, then the query's filters.
	var conds []string
	for _, pc := range policies {
		cond, err := c.policyCondition(pc)
		if err != nil {
			return "", err
		}
		conds = append(conds, cond)
	}
	var userCond func(f rowFilter) (string, error)
	userCond = func(f rowFilter) (string, error) {
		if f.isGroup() {
			parts := make([]string, len(f.kids))
			for i, k := range f.kids {
				cond, err := userCond(k)
				if err != nil {
					return "", err
				}
				parts[i] = "(" + cond + ")"
			}
			return "(" + strings.Join(parts, " "+strings.ToUpper(string(f.op))+" ") + ")", nil
		}
		e, err := c.dimExpr(f.f.model, f.f.dim)
		if err != nil {
			return "", err
		}
		if shift != nil && shift.timeDim == f.f.dim {
			// Filter the shifted time, so "2024" selects the rows compared
			// with 2024: those from the previous period.
			typ := f.f.dim.Type
			if typ == TypeTimestampTZ {
				typ = TypeTimestamp
			}
			if e, err = c.d.AddInterval(e, typ, shift.grain, shift.offset); err != nil {
				return "", err
			}
		}
		return c.condition(e, f.op, f.values)
	}
	for _, f := range filters {
		cond, err := userCond(f)
		if err != nil {
			return "", err
		}
		conds = append(conds, cond)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	// Dimension expressions.
	dimSQL := make([]string, len(dims))
	for i, x := range dims {
		if dimSQL[i], err = c.selectedDim(x, tz, shift); err != nil {
			return "", err
		}
		if x.masked {
			dimSQL[i] = maskedDim(dimSQL[i])
		}
	}

	// Measure inputs: the value to aggregate, with the measure's own filters
	// folded in as CASE WHEN so that measures with different filters share
	// one scan. An empty input means "count rows".
	input := func(f field) (string, error) {
		x := f.meas
		var v string
		var err error
		switch {
		case x.Expr != "":
			v, err = c.rawExpr(root, x.Expr)
		case x.Column != "":
			v, err = c.column(root, x.Column)
		}
		if err != nil || len(mfs[f.name]) == 0 {
			return v, err
		}
		var cs []string
		for _, mf := range mfs[f.name] {
			e, err := c.dimExpr(mf.f.model, mf.f.dim)
			if err != nil {
				return "", err
			}
			cond, err := c.condition(e, mf.op, mf.values)
			if err != nil {
				return "", err
			}
			cs = append(cs, cond)
		}
		if v == "" {
			v = "1"
		}
		return "CASE WHEN " + strings.Join(cs, " AND ") + " THEN " + v + " END", nil
	}

	// Two levels: the inner SELECT computes row-level values (dimensions
	// with grains, measure inputs); the outer one aggregates them grouped by
	// alias. Grouping by alias keeps parameters out of GROUP BY. When a join
	// can multiply root's rows, the inner SELECT is DISTINCT over root's
	// primary key plus the dimensions, so each root row counts once per
	// dimension combination (fan-out protection).
	if fanned && len(ms) > 0 && len(root.PrimaryKey) == 0 {
		return "", queryErr("joining from %q can multiply its rows; set primary_key on %q to aggregate its measures safely", root.Name, root.Name)
	}
	var innerSel []string
	if fanned {
		for i, k := range root.PrimaryKey {
			col, err := c.column(root, k)
			if err != nil {
				return "", err
			}
			innerSel = append(innerSel, col+" AS "+c.qi("k"+strconv.Itoa(i)))
		}
	}
	for i, x := range dims {
		innerSel = append(innerSel, dimSQL[i]+" AS "+c.qi(x.alias))
	}
	inputs := make([]string, len(ms))
	countKeys := make([]bool, len(ms)) // aggregate as COUNT(DISTINCT v)
	for i, f := range ms {
		if inputs[i], err = input(f); err != nil {
			return "", err
		}
		if fanned && f.meas.Agg == AggCount && inputs[i] != "" {
			// Count root rows matching the filters/non-NULL column: count
			// distinct keys, since DISTINCT alone keeps a key once per value.
			if len(root.PrimaryKey) != 1 {
				return "", queryErr("measure %q: a filtered count across a one-to-many join needs a single-column primary_key on %q", f.name, root.Name)
			}
			key, err := c.column(root, root.PrimaryKey[0])
			if err != nil {
				return "", err
			}
			inputs[i] = "CASE WHEN " + inputs[i] + " IS NOT NULL THEN " + key + " END"
			countKeys[i] = true
		}
		if inputs[i] != "" {
			innerSel = append(innerSel, inputs[i]+" AS "+c.qi("v"+strconv.Itoa(i)))
		}
	}
	if len(innerSel) == 0 {
		innerSel = append(innerSel, "1 AS "+c.qi("one"))
	}
	distinct := ""
	if fanned {
		distinct = "DISTINCT "
	}
	dd := c.qi("d")
	var sel, group []string
	for _, x := range dims {
		sel = append(sel, dd+"."+c.qi(x.alias)+" AS "+c.qi(x.alias))
		group = append(group, dd+"."+c.qi(x.alias))
	}
	for i, f := range ms {
		var agg string
		switch {
		case inputs[i] == "" && fanned && len(root.PrimaryKey) == 1:
			agg, err = c.d.Aggregate(AggCountDistinct, dd+"."+c.qi("k0"))
		case inputs[i] == "":
			// Not fanned: one inner row per root row. Fanned with a
			// composite key: DISTINCT left one row per key and dimensions.
			agg, err = c.d.Aggregate(AggCount, "")
		case countKeys[i]:
			agg, err = c.d.Aggregate(AggCountDistinct, dd+"."+c.qi("v"+strconv.Itoa(i)))
		default:
			agg, err = c.d.Aggregate(f.meas.Agg, dd+"."+c.qi("v"+strconv.Itoa(i)))
		}
		if err != nil {
			return "", err
		}
		sel = append(sel, agg+" AS "+c.qi(measAlias[f.name]))
	}
	sql := "SELECT " + strings.Join(sel, ", ") + " FROM (SELECT " + distinct + strings.Join(innerSel, ", ") + " FROM " + from + where + ") " + dd
	if len(group) > 0 {
		sql += " GROUP BY " + strings.Join(group, ", ")
	}
	return sql, nil
}

// condition renders a filter on expr with bound values.
func (c *compiler) condition(expr string, op FilterOp, vals []any) (string, error) {
	p := func(i int) string { return c.param(vals[i]) }
	switch op {
	case OpEq:
		return "(" + expr + " = " + p(0) + ")", nil
	case OpNeq:
		// NULL is "not equal" to any value, as users expect.
		return "(" + expr + " <> " + p(0) + " OR " + expr + " IS NULL)", nil
	case OpIn, OpNotIn:
		ps := make([]string, len(vals))
		for i := range vals {
			ps[i] = p(i)
		}
		if op == OpIn {
			return "(" + expr + " IN (" + strings.Join(ps, ", ") + "))", nil
		}
		return "(" + expr + " NOT IN (" + strings.Join(ps, ", ") + ") OR " + expr + " IS NULL)", nil
	case OpGt:
		return "(" + expr + " > " + p(0) + ")", nil
	case OpGte:
		return "(" + expr + " >= " + p(0) + ")", nil
	case OpLt:
		return "(" + expr + " < " + p(0) + ")", nil
	case OpLte:
		return "(" + expr + " <= " + p(0) + ")", nil
	case OpBetween:
		return "(" + expr + " >= " + p(0) + " AND " + expr + " <= " + p(1) + ")", nil
	case OpNotBetween:
		// NULL is outside any range, as with not_in and neq.
		return "(" + expr + " < " + p(0) + " OR " + expr + " > " + p(1) + " OR " + expr + " IS NULL)", nil
	case OpContains, OpNotContains, OpStartsWith, OpEndsWith:
		s, _ := vals[0].(string)
		pattern := "%" + EscapeLikeFor(c.d, s) + "%"
		switch op {
		case OpStartsWith:
			pattern = EscapeLikeFor(c.d, s) + "%"
		case OpEndsWith:
			pattern = "%" + EscapeLikeFor(c.d, s)
		}
		cond := c.d.ContainsInsensitive(expr, c.param(pattern))
		if op == OpNotContains {
			return "(NOT " + cond + " OR " + expr + " IS NULL)", nil
		}
		return cond, nil
	case OpIsNull:
		return "(" + expr + " IS NULL)", nil
	case OpNotNull:
		return "(" + expr + " IS NOT NULL)", nil
	}
	return "", queryErr("unknown operator %q", op)
}
