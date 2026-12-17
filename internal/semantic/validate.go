// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Severity grades a validation issue.
type Severity string

// Severities. Errors make a project invalid; warnings do not.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Issue is one validation finding.
type Issue struct {
	Severity Severity `json:"severity"`
	// Path locates the offending field, e.g. "models[0].dimensions[2].type".
	Path    string `json:"path"`
	Message string `json:"message"`
	// File and Line are set when the project was loaded from YAML.
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
}

func (i Issue) String() string {
	var b strings.Builder
	if i.File != "" {
		b.WriteString(i.File)
		if i.Line > 0 {
			b.WriteString(":" + strconv.Itoa(i.Line))
		}
		b.WriteString(": ")
	}
	b.WriteString(string(i.Severity) + ": ")
	if i.Path != "" {
		b.WriteString(i.Path + ": ")
	}
	b.WriteString(i.Message)
	return b.String()
}

// Issues is a list of validation findings.
type Issues []Issue

// HasErrors reports whether any issue is an error.
func (is Issues) HasErrors() bool {
	return slices.ContainsFunc(is, func(i Issue) bool { return i.Severity == SeverityError })
}

// Err returns a *ValidationError holding all issues if any is an error, else nil.
func (is Issues) Err() error {
	if !is.HasErrors() {
		return nil
	}
	return &ValidationError{Issues: is}
}

// ValidationError reports an invalid project.
type ValidationError struct{ Issues Issues }

func (e *ValidationError) Error() string {
	var errs []string
	for _, i := range e.Issues {
		if i.Severity == SeverityError {
			errs = append(errs, i.String())
		}
	}
	if len(errs) == 1 {
		return "semantic: invalid model: " + errs[0]
	}
	return fmt.Sprintf("semantic: invalid model: %d errors:\n  %s", len(errs), strings.Join(errs, "\n  "))
}

// Column describes a source column, as known to the data source catalogue.
type Column struct {
	Name string
	Type DataType
}

// Catalog gives validation access to source table metadata. It is optional:
// without it, column references are not checked.
type Catalog interface {
	// Columns returns the columns of a table, and false if the table is unknown.
	Columns(dataSource string, table TableRef) ([]Column, bool)
}

// ValidateOptions tunes Validate.
type ValidateOptions struct {
	// Catalog, if set, is used to check that tables and columns exist.
	Catalog Catalog
}

const maxNameLen = 63

var nameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ValidName reports whether s is a valid model, field or segment name: a
// lower-case letter followed by lower-case letters, digits or underscores, at
// most 63 bytes.
func ValidName(s string) bool { return len(s) <= maxNameLen && nameRE.MatchString(s) }

// Validate checks a project and returns every issue found. The project is
// valid when the result has no errors (see Issues.Err).
func Validate(p *Project, opts ValidateOptions) Issues {
	v := &validator{p: p, opts: opts}
	v.project()
	return v.issues
}

type validator struct {
	p      *Project
	opts   ValidateOptions
	issues Issues
}

func (v *validator) errorf(path, format string, args ...any) {
	v.issues = append(v.issues, Issue{Severity: SeverityError, Path: path, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) warnf(path, format string, args ...any) {
	v.issues = append(v.issues, Issue{Severity: SeverityWarning, Path: path, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) project() {
	if msg := versionProblem(v.p.Version); msg != "" {
		v.errorf("version", "%s", msg)
	}
	seen := map[string]bool{}
	for i, m := range v.p.Models {
		path := fmt.Sprintf("models[%d]", i)
		if m == nil {
			v.errorf(path, "empty model")
			continue
		}
		if seen[m.Name] && m.Name != "" {
			v.errorf(path+".name", "duplicate model name %q", m.Name)
		}
		seen[m.Name] = true
	}
	for i, m := range v.p.Models {
		if m != nil {
			v.model(fmt.Sprintf("models[%d]", i), m)
		}
	}
	v.joinGraph()
	v.metricCycles()
}

func versionProblem(version int) string {
	switch version {
	case CurrentVersion:
		return ""
	case 0:
		return fmt.Sprintf("missing; set version: %d", CurrentVersion)
	default:
		return fmt.Sprintf("unsupported version %d; this Kpivia understands version %d", version, CurrentVersion)
	}
}

func (v *validator) name(path, kind, name string) {
	switch {
	case name == "":
		v.errorf(path, "%s name is required", kind)
	case !ValidName(name):
		v.errorf(path, "invalid %s name %q: use lower-case letters, digits and underscores, starting with a letter (at most %d characters)", kind, name, maxNameLen)
	}
}

func (v *validator) model(path string, m *Model) {
	v.name(path+".name", "model", m.Name)
	if m.DataSource == "" {
		v.errorf(path+".data_source", "data source is required")
	}
	var cols map[string]Column
	switch {
	case m.Table != nil && m.SQL != "":
		v.errorf(path, "set either table or sql, not both")
	case m.Table == nil && m.SQL == "":
		v.errorf(path, "a source is required: set table or sql")
	case m.Table != nil:
		cols = v.table(path+".table", m)
	default:
		v.sourceSQL(path+".sql", m.SQL)
	}
	checkCol := func(p, col string) {
		if cols == nil || col == "" {
			return
		}
		if _, ok := cols[col]; !ok {
			v.errorf(p, "column %q not found in %s%s", col, strings.Join(m.Table.Parts(), "."), suggest(col, mapKeys(cols)))
		}
	}

	pk := map[string]bool{}
	for i, c := range m.PrimaryKey {
		p := fmt.Sprintf("%s.primary_key[%d]", path, i)
		if err := CheckIdent(c, 0); err != nil {
			v.errorf(p, "invalid column: %v", err)
		}
		if pk[c] {
			v.errorf(p, "duplicate column %q", c)
		}
		pk[c] = true
		checkCol(p, c)
	}

	fields := map[string]string{} // name -> kind
	claim := func(p, kind, name string) {
		if name == "" {
			return
		}
		if prev, dup := fields[name]; dup {
			v.errorf(p, "%s name %q is already used by a %s in model %q", kind, name, prev, m.Name)
			return
		}
		fields[name] = kind
	}
	for i, d := range m.Dimensions {
		p := fmt.Sprintf("%s.dimensions[%d]", path, i)
		if d == nil {
			v.errorf(p, "empty dimension")
			continue
		}
		claim(p+".name", "dimension", d.Name)
		v.dimension(p, d, cols)
		checkCol(p+".column", d.SourceColumn())
	}
	for i, x := range m.Measures {
		p := fmt.Sprintf("%s.measures[%d]", path, i)
		if x == nil {
			v.errorf(p, "empty measure")
			continue
		}
		claim(p+".name", "measure", x.Name)
		v.measure(p, m, x)
		checkCol(p+".column", x.Column)
	}
	for i, x := range m.Metrics {
		p := fmt.Sprintf("%s.metrics[%d]", path, i)
		if x == nil {
			v.errorf(p, "empty metric")
			continue
		}
		claim(p+".name", "metric", x.Name)
		v.metric(p, m, x)
	}
	for i, x := range m.Parameters {
		p := fmt.Sprintf("%s.parameters[%d]", path, i)
		if x == nil {
			v.errorf(p, "empty parameter")
			continue
		}
		claim(p+".name", "parameter", x.Name)
		v.parameter(p, x)
	}
	for i, s := range m.Segments {
		p := fmt.Sprintf("%s.segments[%d]", path, i)
		if s == nil {
			v.errorf(p, "empty segment")
			continue
		}
		claim(p+".name", "segment", s.Name)
		v.name(p+".name", "segment", s.Name)
		if len(s.Filters) == 0 {
			v.errorf(p+".filters", "a segment needs at least one filter")
		}
		v.filters(p+".filters", m, s.Filters)
	}
	joined := map[string]bool{}
	for i, j := range m.Joins {
		p := fmt.Sprintf("%s.joins[%d]", path, i)
		if j == nil {
			v.errorf(p, "empty join")
			continue
		}
		if joined[j.Model] {
			v.errorf(p+".model", "model %q is joined twice; joins must be unambiguous", j.Model)
		}
		joined[j.Model] = true
		v.join(p, m, j, checkCol)
	}
	if len(m.Dimensions) == 0 && len(m.Measures) == 0 && len(m.Metrics) == 0 {
		v.warnf(path, "model %q declares no dimensions or measures", m.Name)
	}
}

func (v *validator) table(path string, m *Model) map[string]Column {
	t := m.Table
	if t.Name == "" {
		v.errorf(path+".name", "table name is required")
		return nil
	}
	for _, part := range []struct{ field, val string }{{"catalog", t.Catalog}, {"schema", t.Schema}, {"name", t.Name}} {
		if part.val == "" {
			continue
		}
		if err := CheckIdent(part.val, 0); err != nil {
			v.errorf(path+"."+part.field, "%v", err)
		}
	}
	if v.opts.Catalog == nil || m.DataSource == "" {
		return nil
	}
	cols, ok := v.opts.Catalog.Columns(m.DataSource, *t)
	if !ok {
		v.errorf(path, "table %s not found in data source %q", strings.Join(t.Parts(), "."), m.DataSource)
		return nil
	}
	out := make(map[string]Column, len(cols))
	for _, c := range cols {
		out[c.Name] = c
	}
	return out
}

var leadingKeyword = regexp.MustCompile(`(?is)^\s*(select|with)\b`)

func (v *validator) sourceSQL(path, sql string) {
	if !leadingKeyword.MatchString(sql) {
		v.errorf(path, "must be a single SELECT (or WITH ... SELECT) statement")
	}
	if strings.Contains(strings.TrimRight(strings.TrimSpace(sql), ";"), ";") || strings.HasSuffix(strings.TrimSpace(sql), ";") {
		v.errorf(path, "must be a single statement without semicolons")
	}
}

var exprRefRE = regexp.MustCompile(`\$\{([^}]*)\}`)

// ExprRefs returns the column names referenced as ${column} in a raw SQL expression.
func ExprRefs(expr string) []string {
	var refs []string
	for _, m := range exprRefRE.FindAllStringSubmatch(expr, -1) {
		refs = append(refs, m[1])
	}
	return refs
}

func (v *validator) expr(path, expr string) {
	if strings.Contains(expr, ";") {
		v.errorf(path, "an expression cannot contain semicolons")
	}
	if strings.Contains(expr, "--") || strings.Contains(expr, "/*") {
		v.errorf(path, "an expression cannot contain SQL comments")
	}
	depth := 0
	for _, r := range expr {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 {
			break
		}
	}
	if depth != 0 {
		v.errorf(path, "unbalanced parentheses")
	}
	for _, ref := range ExprRefs(expr) {
		if err := CheckIdent(ref, 0); err != nil {
			v.errorf(path, "invalid column reference ${%s}: %v", ref, err)
		}
	}
	if strings.Count(expr, "${") != len(ExprRefs(expr)) {
		v.errorf(path, "unterminated ${ column reference")
	}
}

func (v *validator) dimension(path string, d *Dimension, cols map[string]Column) {
	v.name(path+".name", "dimension", d.Name)
	switch {
	case d.Type == "":
		if c, ok := cols[d.SourceColumn()]; ok && c.Type != TypeUnknown {
			v.errorf(path+".type", "type is required (the column is %s)", c.Type)
		} else {
			v.errorf(path+".type", "type is required: one of %s", joinQuoted(DataTypes))
		}
	case !d.Type.Valid():
		v.errorf(path+".type", "unknown type %q%s; use one of %s", d.Type, suggest(string(d.Type), stringsOf(DataTypes)), joinQuoted(DataTypes))
	default:
		if c, ok := cols[d.SourceColumn()]; ok && c.Type != TypeUnknown && c.Type != d.Type && d.Expr == "" {
			v.warnf(path+".type", "declared %s but column %q is %s", d.Type, d.SourceColumn(), c.Type)
		}
	}
	if d.Column != "" && d.Expr != "" {
		v.errorf(path, "set either column or expr, not both")
	}
	if d.Column != "" {
		if err := CheckIdent(d.Column, 0); err != nil {
			v.errorf(path+".column", "%v", err)
		}
	}
	if d.Expr != "" {
		v.expr(path+".expr", d.Expr)
	}
	if len(d.TimeGrains) > 0 && !d.Type.Temporal() {
		v.errorf(path+".time_grains", "time grains apply only to date and timestamp dimensions, not %s", d.Type)
	}
	for i, g := range d.TimeGrains {
		p := fmt.Sprintf("%s.time_grains[%d]", path, i)
		switch {
		case !g.Valid():
			v.errorf(p, "unknown time grain %q%s; use one of %s", g, suggest(string(g), stringsOf(TimeGrains)), joinQuoted(TimeGrains))
		case d.Type == TypeDate && g.Finer(GrainDay):
			v.errorf(p, "a date has no %s grain", g)
		}
	}
	if d.PII != PIINone && !slices.Contains(PIIKinds, d.PII) {
		v.errorf(path+".pii", "unknown PII kind %q: use one of %s", d.PII, joinQuoted(PIIKinds))
	}
	if len(d.Format) > 200 {
		v.errorf(path+".format", "format is longer than 200 characters")
	}
}

func (v *validator) measure(path string, m *Model, x *Measure) {
	v.name(path+".name", "measure", x.Name)
	switch {
	case x.Agg == "":
		v.errorf(path+".agg", "aggregation is required: one of %s", joinQuoted(AggFuncs))
	case !x.Agg.Valid():
		v.errorf(path+".agg", "unknown aggregation %q%s; use one of %s", x.Agg, suggest(string(x.Agg), stringsOf(AggFuncs)), joinQuoted(AggFuncs))
	}
	if x.Column != "" && x.Expr != "" {
		v.errorf(path, "set either column or expr, not both")
	}
	if x.Column == "" && x.Expr == "" && x.Agg != AggCount {
		v.errorf(path, "%s needs a column or expr to aggregate", x.Agg)
	}
	if x.Column != "" {
		if err := CheckIdent(x.Column, 0); err != nil {
			v.errorf(path+".column", "%v", err)
		}
	}
	if x.Expr != "" {
		v.expr(path+".expr", x.Expr)
	}
	v.filters(path+".filters", m, x.Filters)
	if len(x.Format) > 200 {
		v.errorf(path+".format", "format is longer than 200 characters")
	}
}

func (v *validator) parameter(path string, x *Parameter) {
	v.name(path+".name", "parameter", x.Name)
	if x.Type != ParamNumber && x.Type != ParamInteger {
		v.errorf(path+".type", "parameter type must be %q or %q", ParamNumber, ParamInteger)
		return
	}
	if x.Min != nil && x.Max != nil && *x.Min > *x.Max {
		v.errorf(path, "min is greater than max")
	}
	if _, err := x.Check(x.Default); err != nil {
		v.errorf(path+".default", "the default is not valid: %v", err)
	}
}

func (v *validator) metric(path string, m *Model, x *Metric) {
	v.name(path+".name", "metric", x.Name)
	switch x.Type {
	case "":
		v.errorf(path+".type", "metric type is required: one of %s", joinQuoted(MetricTypes))
		return
	case MetricRatio:
		if x.Numerator == "" || x.Denominator == "" {
			v.errorf(path, "a ratio needs numerator and denominator")
		}
	case MetricDerived:
		if x.Expr == "" {
			v.errorf(path+".expr", "a derived metric needs expr")
			return
		}
		n, err := parseMetricExpr(x.Expr)
		if err != nil {
			v.errorf(path+".expr", "%v", err)
			return
		}
		for _, name := range exprParams(n) {
			if m.Parameter(name) == nil {
				v.errorf(path+".expr", "unknown parameter %q in model %q%s", name, m.Name, suggest(name, paramNames(m)))
			}
		}
	case MetricCumulative, MetricPeriodOverPeriod:
		meas := m.Measure(x.Measure)
		switch {
		case x.Measure == "":
			v.errorf(path+".measure", "measure is required")
		case meas == nil:
			v.errorf(path+".measure", "unknown measure %q in model %q%s", x.Measure, m.Name, suggest(x.Measure, fieldNames(m.Measures)))
		case x.Type == MetricCumulative:
			if _, ok := cumulativeAgg(meas.Agg); !ok {
				v.errorf(path+".measure", "a running total needs a sum, count, min or max measure; %q is %s", meas.Name, meas.Agg)
			}
		}
		td := m.Dimension(x.TimeDimension)
		switch {
		case x.TimeDimension == "":
			v.errorf(path+".time_dimension", "time_dimension is required")
		case td == nil:
			v.errorf(path+".time_dimension", "unknown dimension %q in model %q%s", x.TimeDimension, m.Name, suggest(x.TimeDimension, fieldNames(m.Dimensions)))
		case !td.Type.Temporal():
			v.errorf(path+".time_dimension", "%q is %s, not a date or timestamp", td.Name, td.Type)
		}
		if x.Type == MetricPeriodOverPeriod {
			if !x.Grain.Valid() {
				v.errorf(path+".grain", "grain is required: one of %s", joinQuoted(TimeGrains))
			}
			if x.Offset < 0 || x.Offset > 1000 {
				v.errorf(path+".offset", "offset must be between 1 and 1000 (default 1)")
			}
			switch x.Comparison {
			case "", ComparisonPrevious, ComparisonDifference, ComparisonRatio:
			default:
				v.errorf(path+".comparison", "unknown comparison %q: use previous, difference or ratio", x.Comparison)
			}
		}
		return
	default:
		v.errorf(path+".type", "unknown metric type %q%s; use one of %s", x.Type, suggest(string(x.Type), stringsOf(MetricTypes)), joinQuoted(MetricTypes))
		return
	}
	deps, _ := metricDeps(x)
	for _, ref := range deps {
		if ref == "" {
			continue
		}
		if _, _, err := v.resolveCalc(m, ref); err != nil {
			v.errorf(path, "%v", err)
		}
	}
	if len(x.Format) > 200 {
		v.errorf(path+".format", "format is longer than 200 characters")
	}
}

// resolveCalc resolves a measure or metric reference written in model m.
func (v *validator) resolveCalc(m *Model, ref string) (*Model, string, error) {
	owner, name := m, ref
	if mod, field, ok := strings.Cut(ref, "."); ok {
		owner, name = v.p.Model(mod), field
		if owner == nil {
			return nil, "", fmt.Errorf("unknown model %q%s", mod, suggest(mod, v.modelNames()))
		}
		if owner != m && !v.reachable(m.Name, owner.Name) {
			return nil, "", fmt.Errorf("model %q is not joined to %q", mod, m.Name)
		}
	}
	if owner.Measure(name) == nil && owner.Metric(name) == nil {
		names := append(fieldNames(owner.Measures), fieldNames(owner.Metrics)...)
		return nil, "", fmt.Errorf("unknown measure or metric %q in model %q%s", name, owner.Name, suggest(name, names))
	}
	return owner, name, nil
}

// metricCycles reports metrics that (indirectly) reference themselves.
func (v *validator) metricCycles() {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var visit func(m *Model, x *Metric) bool
	visit = func(m *Model, x *Metric) bool {
		key := m.Name + "." + x.Name
		switch state[key] {
		case visiting:
			return true
		case done:
			return false
		}
		state[key] = visiting
		deps, _ := metricDeps(x)
		for _, ref := range deps {
			owner, name, err := v.resolveCalc(m, ref)
			if err != nil {
				continue
			}
			if dep := owner.Metric(name); dep != nil && visit(owner, dep) {
				return true
			}
		}
		state[key] = done
		return false
	}
	for i, m := range v.p.Models {
		if m == nil {
			continue
		}
		for k, x := range m.Metrics {
			if x == nil {
				continue
			}
			for key := range state {
				if state[key] == visiting {
					delete(state, key)
				}
			}
			if visit(m, x) {
				v.errorf(fmt.Sprintf("models[%d].metrics[%d]", i, k), "metric %q references itself", x.Name)
			}
		}
	}
}

type named interface{ fieldName() string }

func (d *Dimension) fieldName() string {
	if d == nil {
		return ""
	}
	return d.Name
}

func (x *Measure) fieldName() string {
	if x == nil {
		return ""
	}
	return x.Name
}

func (x *Metric) fieldName() string {
	if x == nil {
		return ""
	}
	return x.Name
}

func fieldNames[T named](xs []T) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, x.fieldName())
	}
	return out
}

func (v *validator) join(path string, m *Model, j *Join, checkCol func(string, string)) {
	target := v.p.Model(j.Model)
	switch {
	case j.Model == "":
		v.errorf(path+".model", "joined model is required")
	case j.Model == m.Name:
		v.errorf(path+".model", "self-joins are not supported")
	case target == nil:
		v.errorf(path+".model", "unknown model %q%s", j.Model, suggest(j.Model, v.modelNames()))
	}
	switch j.Relationship {
	case ManyToOne, OneToOne, OneToMany, ManyToMany:
	case "":
		v.errorf(path+".relationship", "relationship is required: many_to_one, one_to_one, one_to_many or many_to_many")
	default:
		v.errorf(path+".relationship", "unknown relationship %q: use many_to_one, one_to_one, one_to_many or many_to_many", j.Relationship)
	}
	switch j.Type {
	case "", JoinLeft, JoinInner:
	default:
		v.errorf(path+".type", "unknown join type %q: use left or inner", j.Type)
	}
	if len(j.On) == 0 {
		v.errorf(path+".on", "at least one key pair is required")
	}
	for i, k := range j.On {
		p := fmt.Sprintf("%s.on[%d]", path, i)
		if err := CheckIdent(k.From, 0); err != nil {
			v.errorf(p+".from", "%v", err)
		}
		if err := CheckIdent(k.To, 0); err != nil {
			v.errorf(p+".to", "%v", err)
		}
		checkCol(p+".from", k.From)
	}
	if target != nil && target.Table != nil && v.opts.Catalog != nil {
		if cols, ok := v.opts.Catalog.Columns(target.DataSource, *target.Table); ok {
			names := map[string]bool{}
			for _, c := range cols {
				names[c.Name] = true
			}
			for i, k := range j.On {
				if k.To != "" && !names[k.To] {
					v.errorf(fmt.Sprintf("%s.on[%d].to", path, i), "column %q not found in model %q", k.To, target.Name)
				}
			}
		}
	}
	if target != nil && target.DataSource != m.DataSource {
		v.errorf(path+".model", "model %q reads data source %q; joins across data sources are not supported", target.Name, target.DataSource)
	}
}

func (v *validator) filters(path string, m *Model, fs []*Filter) {
	for i, f := range fs {
		p := fmt.Sprintf("%s[%d]", path, i)
		if f == nil {
			v.errorf(p, "empty filter")
			continue
		}
		v.filter(p, m, f)
	}
}

func (v *validator) filter(path string, m *Model, f *Filter) {
	var dim *Dimension
	switch f.Dimension {
	case "":
		v.errorf(path+".dimension", "dimension is required")
	default:
		owner, name := m, f.Dimension
		if mod, field, ok := strings.Cut(f.Dimension, "."); ok {
			owner = v.p.Model(mod)
			name = field
			if owner == nil {
				v.errorf(path+".dimension", "unknown model %q%s", mod, suggest(mod, v.modelNames()))
				break
			}
			if owner != m && !v.reachable(m.Name, owner.Name) {
				v.errorf(path+".dimension", "model %q is not joined to %q", mod, m.Name)
				break
			}
		}
		dim = owner.Dimension(name)
		if dim == nil {
			var names []string
			for _, d := range owner.Dimensions {
				names = append(names, d.Name)
			}
			v.errorf(path+".dimension", "unknown dimension %q in model %q%s", name, owner.Name, suggest(name, names))
		}
	}
	if !slices.Contains(FilterOps, f.Op) {
		v.errorf(path+".op", "unknown operator %q%s; use one of %s", f.Op, suggest(string(f.Op), stringsOf(FilterOps)), joinQuoted(FilterOps))
		return
	}
	lo, hi := f.Op.Arity()
	switch n := len(f.Values); {
	case n < lo:
		v.errorf(path+".values", "%s needs %s", f.Op, plural(lo, hi))
	case hi >= 0 && n > hi:
		v.errorf(path+".values", "%s takes %s, got %d", f.Op, plural(lo, hi), n)
	}
	for i, val := range f.Values {
		if !isScalar(val) {
			v.errorf(fmt.Sprintf("%s.values[%d]", path, i), "values must be strings, numbers or booleans")
		}
	}
	if dim == nil || !dim.Type.Valid() {
		return
	}
	switch f.Op {
	case OpContains, OpNotContains, OpStartsWith, OpEndsWith:
		if dim.Type != TypeString {
			v.errorf(path+".op", "%s applies to string dimensions; %q is %s", f.Op, dim.Name, dim.Type)
		}
	case OpGt, OpGte, OpLt, OpLte, OpBetween, OpNotBetween:
		if dim.Type == TypeBoolean || dim.Type == TypeJSON {
			v.errorf(path+".op", "%s does not apply to %s dimension %q", f.Op, dim.Type, dim.Name)
		}
	}
}

func plural(lo, hi int) string {
	switch {
	case lo == hi && lo == 0:
		return "no values"
	case lo == hi && lo == 1:
		return "exactly one value"
	case lo == hi:
		return fmt.Sprintf("exactly %d values", lo)
	default:
		return "at least one value"
	}
}

func isScalar(v any) bool {
	switch v.(type) {
	case string, bool, json.Number, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return true
	}
	return false
}

// joinGraph checks the join graph: ambiguous paths and fan-out risks.
func (v *validator) joinGraph() {
	for i, m := range v.p.Models {
		if m == nil {
			continue
		}
		// Breadth-first search counting shortest paths to each model.
		dist := map[string]int{m.Name: 0}
		paths := map[string]int{m.Name: 1}
		queue := []string{m.Name}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, next := range v.neighbours(cur) {
				if _, seen := dist[next]; !seen {
					dist[next] = dist[cur] + 1
					paths[next] = paths[cur]
					queue = append(queue, next)
				} else if dist[next] == dist[cur]+1 {
					paths[next] += paths[cur]
				}
			}
		}
		for _, other := range v.modelNames() {
			if paths[other] > 1 {
				v.warnf(fmt.Sprintf("models[%d]", i), "model %q is reachable from %q along %d equally short join paths; queries combining them are ambiguous and will be rejected", other, m.Name, paths[other])
			}
		}
	}
	for i, m := range v.p.Models {
		if m == nil {
			continue
		}
		for k, j := range m.Joins {
			if j == nil {
				continue
			}
			// The model whose rows can be multiplied needs a primary key for
			// fan-out protection.
			if j.Relationship.Fans() && len(m.Measures) > 0 && len(m.PrimaryKey) == 0 {
				v.warnf(fmt.Sprintf("models[%d].joins[%d]", i, k), "join to %q can multiply rows of %q; set primary_key on %q so its measures are not double counted", j.Model, m.Name, m.Name)
			}
			if t := v.p.Model(j.Model); t != nil && j.Relationship == ManyToOne && len(t.Measures) > 0 && len(m.PrimaryKey) == 0 {
				// Querying t's measures with m's dimensions fans t out.
				v.warnf(fmt.Sprintf("models[%d].joins[%d]", i, k), "measures of %q grouped by dimensions of %q can be double counted; set primary_key on %q", t.Name, m.Name, t.Name)
			}
		}
	}
}

// neighbours returns the models directly joined to name, in either direction.
func (v *validator) neighbours(name string) []string {
	var out []string
	for _, m := range v.p.Models {
		if m == nil {
			continue
		}
		for _, j := range m.Joins {
			if j == nil || v.p.Model(j.Model) == nil {
				continue
			}
			switch name {
			case m.Name:
				out = append(out, j.Model)
			case j.Model:
				out = append(out, m.Name)
			}
		}
	}
	return out
}

func (v *validator) reachable(from, to string) bool {
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == to {
			return true
		}
		for _, n := range v.neighbours(cur) {
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return false
}

func (v *validator) modelNames() []string {
	var names []string
	for _, m := range v.p.Models {
		if m != nil && m.Name != "" {
			names = append(names, m.Name)
		}
	}
	return names
}

func joinQuoted[T ~string](xs []T) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = string(x)
	}
	return strings.Join(q, ", ")
}

func stringsOf[T ~string](xs []T) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = string(x)
	}
	return out
}

func mapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// suggest returns ` (did you mean "x"?)` for the closest candidate, if close enough.
func suggest(got string, candidates []string) string {
	best, bestDist := "", len(got)/2+2
	for _, c := range candidates {
		if d := levenshtein(strings.ToLower(got), strings.ToLower(c)); d < bestDist {
			best, bestDist = c, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(" (did you mean %q?)", best)
}

// maxSuggestLen bounds the strings compared for suggestions: the distance
// takes time proportional to the product of the lengths.
const maxSuggestLen = 256

// levenshtein returns the edit distance between a and b, or a large number
// if either is longer than maxSuggestLen.
func levenshtein(a, b string) int {
	if len(a) > maxSuggestLen || len(b) > maxSuggestLen {
		return maxSuggestLen + 1
	}
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func paramNames(m *Model) []string {
	var out []string
	for _, x := range m.Parameters {
		if x != nil {
			out = append(out, x.Name)
		}
	}
	return out
}
