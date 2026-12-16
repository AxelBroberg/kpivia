package grid

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Limits that bound the work one request can ask for.
const (
	MaxSteps         = 200
	MaxFormulaLen    = 8192
	MaxNameLen       = 128
	MaxPageSize      = 100000
	maxBucketEdges   = 99
	maxBucketGroups  = 256
	maxBucketValues  = 10000
	maxBucketTiers   = 64
	maxQuantileCount = 100
	maxGroupColumns  = 32
	maxAggregates    = 128
	maxSelectColumns = 512
	maxSortColumns   = 16
	maxTopN          = 100000
	maxBucketTopN    = 1000
)

// Query is a spreadsheet-style analysis: a semantic base query followed by
// named steps, each running on the columns the previous one left.
type Query struct {
	Base     semantic.Query `json:"base"`
	Steps    []Step         `json:"steps,omitempty"`
	Sort     []Sort         `json:"sort,omitempty"`
	Offset   int64          `json:"offset,omitempty"`
	Limit    int64          `json:"limit,omitempty"`
	Totals   bool           `json:"totals,omitempty"`
	Explain  bool           `json:"explain,omitempty"`
	TimeZone string         `json:"timeZone,omitempty"`
	// Through replays the steps up to and including the step with this id.
	Through string `json:"through,omitempty"`
}

// Sort orders the final result by an output column.
type Sort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc,omitempty"`
}

// Op selects what a Step does.
type Op string

// Step operations.
const (
	OpFormula    Op = "formula"
	OpFilter     Op = "filter"
	OpGroup      Op = "group"
	OpBucket     Op = "bucket"
	OpKeepGroups Op = "keepGroups"
	OpTopN       Op = "topN"
	OpSelect     Op = "select"
	OpPivot      Op = "pivot"
)

// Step is one named step. Exactly the spec that matches Op is set.
type Step struct {
	ID         string          `json:"id"`
	Label      string          `json:"label,omitempty"`
	Disabled   bool            `json:"disabled,omitempty"`
	Op         Op              `json:"op"`
	Formula    *FormulaStep    `json:"formula,omitempty"`
	Filter     *FilterStep     `json:"filter,omitempty"`
	Group      *GroupStep      `json:"group,omitempty"`
	Bucket     *BucketStep     `json:"bucket,omitempty"`
	KeepGroups *KeepGroupsStep `json:"keepGroups,omitempty"`
	TopN       *TopNStep       `json:"topN,omitempty"`
	Select     *SelectStep     `json:"select,omitempty"`
	Pivot      *PivotStep      `json:"pivot,omitempty"`
}

// FormulaStep adds or replaces a column from a formula.
type FormulaStep struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
	Replace    bool   `json:"replace,omitempty"`
}

// FilterStep keeps the rows for which Expression is true.
type FilterStep struct {
	Expression string `json:"expression"`
}

// GroupStep groups by columns and aggregates.
type GroupStep struct {
	By         []string    `json:"by"`
	Aggregates []Aggregate `json:"aggregates,omitempty"`
	Subtotals  bool        `json:"subtotals,omitempty"`
}

// Aggregate is a named aggregate formula.
type Aggregate struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// BucketMethod selects how a BucketStep makes groups.
type BucketMethod string

// Bucket methods.
const (
	BucketWidth      BucketMethod = "width"
	BucketEdges      BucketMethod = "edges"
	BucketQuantile   BucketMethod = "quantile"
	BucketConditions BucketMethod = "conditions"
	BucketValues     BucketMethod = "values"
	BucketDateParts  BucketMethod = "dateParts"
	BucketTopN       BucketMethod = "topN"
)

// BucketStep creates a group column. Exactly the spec that matches Method is set.
type BucketStep struct {
	Name       string           `json:"name"`
	Column     string           `json:"column,omitempty"`
	Method     BucketMethod     `json:"method"`
	Width      *WidthBuckets    `json:"width,omitempty"`
	Edges      *EdgeBuckets     `json:"edges,omitempty"`
	Quantile   *QuantileBuckets `json:"quantile,omitempty"`
	Conditions *ConditionTiers  `json:"conditions,omitempty"`
	Values     *ValueGroups     `json:"values,omitempty"`
	DateParts  *DatePartBuckets `json:"dateParts,omitempty"`
	TopN       *TopNBuckets     `json:"topN,omitempty"`
}

// WidthBuckets are equal-width bins.
type WidthBuckets struct {
	Size  float64 `json:"size"`
	Start float64 `json:"start,omitempty"`
}

// EdgeBuckets are bins between custom, ascending edges.
type EdgeBuckets struct {
	Edges       []float64 `json:"edges"`
	Labels      []string  `json:"labels,omitempty"`
	RightClosed bool      `json:"rightClosed,omitempty"`
}

// QuantileBuckets are equal-count bins.
type QuantileBuckets struct {
	Count  int      `json:"count"`
	Labels []string `json:"labels,omitempty"`
}

// ConditionTiers are IFS-style tiers; the first match wins.
type ConditionTiers struct {
	Tiers     []Tier `json:"tiers"`
	Otherwise string `json:"otherwise,omitempty"`
}

// Tier is one labelled condition.
type Tier struct {
	When  string `json:"when"`
	Label string `json:"label"`
}

// ValueGroups put chosen values into labelled groups.
type ValueGroups struct {
	Groups    []ValueGroup `json:"groups"`
	Otherwise string       `json:"otherwise,omitempty"`
}

// ValueGroup is a label and the values it covers.
type ValueGroup struct {
	Label  string `json:"label"`
	Values []any  `json:"values"`
}

// DatePart is a calendar component to group by.
type DatePart string

// Date parts.
const (
	PartYear          DatePart = "year"
	PartQuarter       DatePart = "quarter"
	PartMonth         DatePart = "month"
	PartWeek          DatePart = "week"
	PartDayOfWeek     DatePart = "dayOfWeek"
	PartDayOfMonth    DatePart = "dayOfMonth"
	PartHour          DatePart = "hour"
	PartFiscalYear    DatePart = "fiscalYear"
	PartFiscalQuarter DatePart = "fiscalQuarter"
	PartFiscalMonth   DatePart = "fiscalMonth"
)

var dateParts = map[DatePart]bool{
	PartYear: true, PartQuarter: true, PartMonth: true, PartWeek: true, PartDayOfWeek: true,
	PartDayOfMonth: true, PartHour: true, PartFiscalYear: true, PartFiscalQuarter: true, PartFiscalMonth: true,
}

// DatePartBuckets groups a date by one of its parts.
type DatePartBuckets struct {
	Part                 DatePart `json:"part"`
	FiscalYearStartMonth int      `json:"fiscalYearStartMonth,omitempty"`
}

// TopNBuckets keeps the N biggest values and lumps the rest together.
type TopNBuckets struct {
	N          int    `json:"n"`
	By         string `json:"by,omitempty"`
	Ascending  bool   `json:"ascending,omitempty"`
	OtherLabel string `json:"otherLabel,omitempty"`
}

// KeepGroupsStep keeps the rows of groups whose aggregates meet Condition.
type KeepGroupsStep struct {
	By        []string `json:"by"`
	Condition string   `json:"condition"`
}

// TopNStep keeps the top or bottom N rows, overall or per group.
type TopNStep struct {
	N         int      `json:"n"`
	RankBy    string   `json:"rankBy"`
	Ascending bool     `json:"ascending,omitempty"`
	By        []string `json:"by,omitempty"`
	Ties      string   `json:"ties,omitempty"` // "rowNumber" (default) or "rank"
}

// PivotShowAs changes how a pivot value is displayed.
type PivotShowAs string

// Show-as modes.
const (
	ShowNormal          PivotShowAs = "normal"
	ShowPercentOfRow    PivotShowAs = "percentOfRow"
	ShowPercentOfColumn PivotShowAs = "percentOfColumn"
	ShowPercentOfTotal  PivotShowAs = "percentOfTotal"
	ShowDiffPrevious    PivotShowAs = "differenceFromPrevious"
)

// PivotStep pivots rows into columns on the server.
type PivotStep struct {
	Rows       []string     `json:"rows"`
	Columns    []string     `json:"columns"`
	Values     []PivotValue `json:"values"`
	Totals     PivotTotals  `json:"totals,omitempty"`
	MaxColumns int          `json:"maxColumns,omitempty"`
	ColumnSort string       `json:"columnSort,omitempty"` // "key" (default) or "valueDesc"
}

// PivotValue is an aggregate shown in the pivot cells.
type PivotValue struct {
	Name       string      `json:"name"`
	Expression string      `json:"expression"`
	ShowAs     PivotShowAs `json:"showAs,omitempty"`
}

// PivotTotals selects which totals a pivot adds.
type PivotTotals struct {
	Rows    bool `json:"rows,omitempty"`
	Columns bool `json:"columns,omitempty"`
	Grand   bool `json:"grand,omitempty"`
}

// Pivot limits.
const (
	DefaultPivotColumns = 50
	MaxPivotColumns     = 200
	maxPivotRows        = 16
	maxPivotColumnDims  = 4
	maxPivotValues      = 32
)

// SelectStep keeps, renames and reorders columns.
type SelectStep struct {
	Columns []SelectColumn `json:"columns"`
}

// SelectColumn names a column to keep and optionally renames it.
type SelectColumn struct {
	Name string `json:"name"`
	As   string `json:"as,omitempty"`
}

var stepIDRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Validate checks the structure of q: limits, unique step ids, and that each
// step carries exactly the spec its op needs. It does not parse formulas or
// resolve columns; the compiler does, with positions.
func (q *Query) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if len(q.Steps) > MaxSteps {
		add("at most %d steps are allowed, got %d", MaxSteps, len(q.Steps))
	}
	if q.Offset < 0 {
		add("offset must not be negative")
	}
	if q.Limit < 0 || q.Limit > MaxPageSize {
		add("limit must be between 1 and %d", MaxPageSize)
	}
	if len(q.Sort) > maxSortColumns {
		add("at most %d sort columns are allowed", maxSortColumns)
	}
	for i, s := range q.Sort {
		if err := checkName(s.Column); err != nil {
			add("sort[%d].column: %v", i, err)
		}
	}
	seen := map[string]bool{}
	for i := range q.Steps {
		st := &q.Steps[i]
		where := fmt.Sprintf("steps[%d]", i)
		if !stepIDRe.MatchString(st.ID) {
			add("%s.id %q must start with a letter and use only a-z, 0-9 and _ (63 characters at most)", where, st.ID)
		} else if seen[st.ID] {
			add("%s.id %q is used by an earlier step", where, st.ID)
		}
		seen[st.ID] = true
		if utf8.RuneCountInString(st.Label) > 200 {
			add("%s.label is longer than 200 characters", where)
		}
		for _, e := range st.validate() {
			add("%s (%s): %v", where, st.ID, e)
		}
	}
	if q.Through != "" && !seen[q.Through] {
		add("through %q is not the id of a step", q.Through)
	}
	return errors.Join(errs...)
}

func (st *Step) validate() []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	// Exactly the spec for Op may be set.
	set := map[Op]bool{
		OpFormula: st.Formula != nil, OpFilter: st.Filter != nil, OpGroup: st.Group != nil,
		OpBucket: st.Bucket != nil, OpKeepGroups: st.KeepGroups != nil, OpTopN: st.TopN != nil, OpSelect: st.Select != nil, OpPivot: st.Pivot != nil,
	}
	if _, known := set[st.Op]; !known {
		return []error{fmt.Errorf("unknown op %q", st.Op)}
	}
	if !set[st.Op] {
		add("op %q needs the %q property", st.Op, st.Op)
	}
	var extra []string
	for op, present := range set {
		if present && op != st.Op {
			extra = append(extra, string(op))
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		add("op %q must not carry %s", st.Op, strings.Join(extra, ", "))
	}
	if !set[st.Op] {
		return errs
	}

	switch st.Op {
	case OpFormula:
		errs = append(errs, checkName2("formula.name", st.Formula.Name)...)
		errs = append(errs, checkExpr("formula.expression", st.Formula.Expression)...)
	case OpFilter:
		errs = append(errs, checkExpr("filter.expression", st.Filter.Expression)...)
	case OpGroup:
		g := st.Group
		errs = append(errs, checkNames("group.by", g.By, 1, maxGroupColumns)...)
		if len(g.Aggregates) > maxAggregates {
			add("group.aggregates: at most %d allowed", maxAggregates)
		}
		for i, a := range g.Aggregates {
			errs = append(errs, checkName2(fmt.Sprintf("group.aggregates[%d].name", i), a.Name)...)
			errs = append(errs, checkExpr(fmt.Sprintf("group.aggregates[%d].expression", i), a.Expression)...)
		}
	case OpBucket:
		errs = append(errs, validateBucket(st.Bucket)...)
	case OpKeepGroups:
		errs = append(errs, checkNames("keepGroups.by", st.KeepGroups.By, 1, maxGroupColumns)...)
		errs = append(errs, checkExpr("keepGroups.condition", st.KeepGroups.Condition)...)
	case OpTopN:
		t := st.TopN
		if t.N < 1 || t.N > maxTopN {
			add("topN.n must be between 1 and %d", maxTopN)
		}
		errs = append(errs, checkExpr("topN.rankBy", t.RankBy)...)
		errs = append(errs, checkNames("topN.by", t.By, 0, maxGroupColumns)...)
		if t.Ties != "" && t.Ties != "rowNumber" && t.Ties != "rank" {
			add(`topN.ties must be "rowNumber" or "rank"`)
		}
	case OpPivot:
		errs = append(errs, validatePivot(st.Pivot)...)
	case OpSelect:
		cols := st.Select.Columns
		if len(cols) == 0 || len(cols) > maxSelectColumns {
			add("select.columns must hold between 1 and %d columns", maxSelectColumns)
		}
		for i, c := range cols {
			errs = append(errs, checkName2(fmt.Sprintf("select.columns[%d].name", i), c.Name)...)
			if c.As != "" {
				errs = append(errs, checkName2(fmt.Sprintf("select.columns[%d].as", i), c.As)...)
			}
		}
	}
	return errs
}

func validateBucket(b *BucketStep) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	errs = append(errs, checkName2("bucket.name", b.Name)...)

	specs := map[BucketMethod]bool{
		BucketWidth: b.Width != nil, BucketEdges: b.Edges != nil, BucketQuantile: b.Quantile != nil,
		BucketConditions: b.Conditions != nil, BucketValues: b.Values != nil, BucketDateParts: b.DateParts != nil, BucketTopN: b.TopN != nil,
	}
	if _, known := specs[b.Method]; !known {
		return append(errs, fmt.Errorf("bucket.method %q is unknown", b.Method))
	}
	if !specs[b.Method] {
		return append(errs, fmt.Errorf("bucket.method %q needs the %q property", b.Method, b.Method))
	}
	for m, present := range specs {
		if present && m != b.Method {
			add("bucket.method %q must not carry %q", b.Method, m)
		}
	}
	if b.Method == BucketConditions {
		if b.Column != "" {
			add("bucket.column is not used by conditions; write the column in each condition")
		}
	} else {
		errs = append(errs, checkName2("bucket.column", b.Column)...)
	}

	switch b.Method {
	case BucketWidth:
		if !(b.Width.Size > 0) || isNaNOrInf(b.Width.Size) || isNaNOrInf(b.Width.Start) {
			add("bucket.width.size must be a positive number")
		}
	case BucketEdges:
		e := b.Edges
		if len(e.Edges) == 0 || len(e.Edges) > maxBucketEdges {
			add("bucket.edges.edges must hold between 1 and %d numbers", maxBucketEdges)
		}
		for i, v := range e.Edges {
			if isNaNOrInf(v) || i > 0 && v <= e.Edges[i-1] {
				add("bucket.edges.edges must be finite and strictly ascending (problem at position %d)", i+1)
				break
			}
		}
		if len(e.Labels) != 0 && len(e.Labels) != len(e.Edges)+1 {
			add("bucket.edges.labels needs %d labels (one more than there are edges), got %d", len(e.Edges)+1, len(e.Labels))
		}
	case BucketQuantile:
		q := b.Quantile
		if q.Count < 2 || q.Count > maxQuantileCount {
			add("bucket.quantile.count must be between 2 and %d", maxQuantileCount)
		}
		if len(q.Labels) != 0 && len(q.Labels) != q.Count {
			add("bucket.quantile.labels needs %d labels, got %d", q.Count, len(q.Labels))
		}
	case BucketConditions:
		c := b.Conditions
		if len(c.Tiers) == 0 || len(c.Tiers) > maxBucketTiers {
			add("bucket.conditions.tiers must hold between 1 and %d tiers", maxBucketTiers)
		}
		for i, t := range c.Tiers {
			errs = append(errs, checkExpr(fmt.Sprintf("bucket.conditions.tiers[%d].when", i), t.When)...)
			if t.Label == "" {
				add("bucket.conditions.tiers[%d].label must not be empty", i)
			}
		}
	case BucketValues:
		v := b.Values
		if len(v.Groups) == 0 || len(v.Groups) > maxBucketGroups {
			add("bucket.values.groups must hold between 1 and %d groups", maxBucketGroups)
		}
		for i, g := range v.Groups {
			if g.Label == "" {
				add("bucket.values.groups[%d].label must not be empty", i)
			}
			if len(g.Values) > maxBucketValues {
				add("bucket.values.groups[%d].values: at most %d values", i, maxBucketValues)
			}
		}
	case BucketDateParts:
		d := b.DateParts
		if !dateParts[d.Part] {
			add("bucket.dateParts.part %q is unknown", d.Part)
		}
		if d.FiscalYearStartMonth < 0 || d.FiscalYearStartMonth > 12 {
			add("bucket.dateParts.fiscalYearStartMonth must be 1 to 12")
		}
	case BucketTopN:
		t := b.TopN
		if t.N < 1 || t.N > maxBucketTopN {
			add("bucket.topN.n must be between 1 and %d", maxBucketTopN)
		}
		if t.By != "" {
			errs = append(errs, checkExpr("bucket.topN.by", t.By)...)
		}
	}
	return errs
}

func isNaNOrInf(f float64) bool {
	return f != f || f > 1.7976931348623157e308 || f < -1.7976931348623157e308
}

func checkName(s string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return errors.New("must not be empty")
	case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
		return errors.New("must be valid text")
	case utf8.RuneCountInString(s) > MaxNameLen:
		return fmt.Errorf("must be at most %d characters", MaxNameLen)
	}
	return nil
}

func checkName2(where, s string) []error {
	if err := checkName(s); err != nil {
		return []error{fmt.Errorf("%s %w", where, err)}
	}
	return nil
}

func checkNames(where string, names []string, minN, maxN int) []error {
	var errs []error
	if len(names) < minN || len(names) > maxN {
		errs = append(errs, fmt.Errorf("%s must hold between %d and %d columns", where, minN, maxN))
	}
	for i, n := range names {
		errs = append(errs, checkName2(fmt.Sprintf("%s[%d]", where, i), n)...)
	}
	return errs
}

func checkExpr(where, s string) []error {
	switch {
	case strings.TrimSpace(s) == "":
		return []error{fmt.Errorf("%s must not be empty", where)}
	case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
		return []error{fmt.Errorf("%s must be valid text", where)}
	case len(s) > MaxFormulaLen:
		return []error{fmt.Errorf("%s is longer than %d bytes", where, MaxFormulaLen)}
	}
	return nil
}

func validatePivot(p *PivotStep) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	errs = append(errs, checkNames("pivot.rows", p.Rows, 0, maxPivotRows)...)
	errs = append(errs, checkNames("pivot.columns", p.Columns, 1, maxPivotColumnDims)...)
	if len(p.Values) == 0 || len(p.Values) > maxPivotValues {
		add("pivot.values must hold between 1 and %d values", maxPivotValues)
	}
	for i, v := range p.Values {
		errs = append(errs, checkName2(fmt.Sprintf("pivot.values[%d].name", i), v.Name)...)
		errs = append(errs, checkExpr(fmt.Sprintf("pivot.values[%d].expression", i), v.Expression)...)
		switch v.ShowAs {
		case "", ShowNormal, ShowPercentOfRow, ShowPercentOfColumn, ShowPercentOfTotal, ShowDiffPrevious:
		default:
			add("pivot.values[%d].showAs %q is unknown", i, v.ShowAs)
		}
	}
	if p.MaxColumns < 0 || p.MaxColumns > MaxPivotColumns {
		add("pivot.maxColumns must be between 1 and %d", MaxPivotColumns)
	}
	if p.ColumnSort != "" && p.ColumnSort != "key" && p.ColumnSort != "valueDesc" {
		add(`pivot.columnSort must be "key" or "valueDesc"`)
	}
	if p.Totals.Grand && (!p.Totals.Rows || !p.Totals.Columns) {
		add("pivot.totals.grand needs both rows and columns totals")
	}
	seen := map[string]bool{}
	for _, c := range append(slices.Clone(p.Rows), p.Columns...) {
		if seen[c] {
			add("pivot column %q is used more than once across rows and columns", c)
		}
		seen[c] = true
	}
	return errs
}
