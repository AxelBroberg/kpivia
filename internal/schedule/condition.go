// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/insight"
)

// Alert states.
const (
	StateOK     = "ok"
	StateFiring = "firing"
	StateNoData = "no_data"
)

// Condition kinds.
const (
	CondThreshold = "threshold"
	CondChange    = "change"
	CondMissing   = "missing"
	CondAnomaly   = "anomaly"
)

// Limits of an anomaly condition's annotations.
const (
	maxSuppressSpans = 50
	maxSpanLabel     = 100
)

// Condition says when an alert fires.
//
//	{"kind":"threshold","column":"revenue","aggregate":"sum","op":"lt","value":1000}
//	{"kind":"change","column":"orders","aggregate":"first","direction":"decrease","percent":20}
//	{"kind":"missing"}
//	{"kind":"anomaly","column":"revenue","timeColumn":"day","sensitivity":"medium"}
//
// threshold compares the aggregated column with value; change compares it with
// the previous evaluation (the first evaluation only records the baseline);
// missing never fires, it only reports no_data when the result is empty. Any
// kind reports no_data when the result has no rows or the value is NULL.
//
// anomaly reads the question's result as a time series (column over
// timeColumn, in any row order) and fires when the latest point is an
// outlier against the seasonal norm of the earlier ones (ADR-0017). It
// takes sensitivity (low, medium, high), direction, season (none,
// day_of_week, hour_of_day; default inferred), minHistory, consecutive,
// skipLast (leave out the period still in progress) and suppress, a list of
// {"from","to","label"} annotations of known causes (dates or timestamps)
// that are neither learned from nor flagged. Too little history reports ok.
type Condition struct {
	Kind      string   `json:"kind"`
	Column    string   `json:"column,omitempty"`
	Aggregate string   `json:"aggregate,omitempty"` // first (default), sum, min, max, avg, count
	Op        string   `json:"op,omitempty"`        // gt, gte, lt, lte, eq, neq
	Value     *float64 `json:"value,omitempty"`
	Direction string   `json:"direction,omitempty"` // increase, decrease, any
	Percent   *float64 `json:"percent,omitempty"`

	TimeColumn  string       `json:"timeColumn,omitempty"`
	Sensitivity string       `json:"sensitivity,omitempty"`
	Season      string       `json:"season,omitempty"`
	MinHistory  int          `json:"minHistory,omitempty"`
	Consecutive int          `json:"consecutive,omitempty"`
	SkipLast    bool         `json:"skipLast,omitempty"`
	Suppress    []Annotation `json:"suppress,omitempty"`
	spans       []insight.Span
}

// Annotation marks a time range with a known cause, so anomaly detection
// leaves it alone. From and To are dates (YYYY-MM-DD, the whole day) or
// RFC 3339 timestamps, both ends included.
type Annotation struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}

func (a Annotation) span() (insight.Span, error) {
	from, ok1 := insight.ParseTime(a.From)
	to, ok2 := insight.ParseTime(a.To)
	if !ok1 || !ok2 {
		return insight.Span{}, fmt.Errorf("%w: annotation dates must be YYYY-MM-DD or RFC 3339", ErrInvalid)
	}
	if _, err := time.Parse(time.DateOnly, a.To); err == nil {
		to = to.Add(24*time.Hour - time.Nanosecond) // the whole day
	}
	if to.Before(from) {
		return insight.Span{}, fmt.Errorf("%w: annotation ends before it starts", ErrInvalid)
	}
	if n := len([]rune(a.Label)); n > maxSpanLabel {
		return insight.Span{}, fmt.Errorf("%w: annotation labels have at most %d characters", ErrInvalid, maxSpanLabel)
	}
	return insight.Span{From: from, To: to, Label: strings.TrimSpace(a.Label)}, nil
}

// ParseCondition decodes and validates a condition.
func ParseCondition(raw []byte) (Condition, error) {
	var c Condition
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("%w: condition: %w", ErrInvalid, err)
	}
	switch c.Aggregate {
	case "":
		c.Aggregate = "first"
	case "first", "sum", "min", "max", "avg", "count":
	default:
		return c, fmt.Errorf("%w: aggregate must be first, sum, min, max, avg or count", ErrInvalid)
	}
	needCol := func() error {
		if c.Column == "" || len(c.Column) > 200 {
			return fmt.Errorf("%w: column is required", ErrInvalid)
		}
		return nil
	}
	finite := func(v *float64, what string) error {
		if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
			return fmt.Errorf("%w: %s must be a finite number", ErrInvalid, what)
		}
		return nil
	}
	switch c.Kind {
	case CondThreshold:
		if err := needCol(); err != nil {
			return c, err
		}
		switch c.Op {
		case "gt", "gte", "lt", "lte", "eq", "neq":
		default:
			return c, fmt.Errorf("%w: op must be gt, gte, lt, lte, eq or neq", ErrInvalid)
		}
		if err := finite(c.Value, "value"); err != nil {
			return c, err
		}
	case CondChange:
		if err := needCol(); err != nil {
			return c, err
		}
		switch c.Direction {
		case "increase", "decrease", "any":
		default:
			return c, fmt.Errorf("%w: direction must be increase, decrease or any", ErrInvalid)
		}
		if err := finite(c.Percent, "percent"); err != nil {
			return c, err
		}
		if *c.Percent < 0 {
			return c, fmt.Errorf("%w: percent must not be negative", ErrInvalid)
		}
	case CondAnomaly:
		if err := needCol(); err != nil {
			return c, err
		}
		if c.TimeColumn == "" || len(c.TimeColumn) > 200 {
			return c, fmt.Errorf("%w: timeColumn is required", ErrInvalid)
		}
		if len(c.Suppress) > maxSuppressSpans {
			return c, fmt.Errorf("%w: at most %d annotations", ErrInvalid, maxSuppressSpans)
		}
		for _, a := range c.Suppress {
			sp, err := a.span()
			if err != nil {
				return c, err
			}
			c.spans = append(c.spans, sp)
		}
		// Detect validates the rest, so the rules live in one place.
		if _, err := insight.Detect(nil, c.params()); err != nil {
			return c, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	case CondMissing:
	default:
		return c, fmt.Errorf("%w: condition kind must be threshold, change, missing or anomaly", ErrInvalid)
	}
	return c, nil
}

// ErrBadColumn means the condition's column is not in the result.
var ErrBadColumn = fmt.Errorf("%w: the condition's column is not in the result", ErrInvalid)

// Outcome is the result of evaluating a condition.
type Outcome struct {
	State string
	Value *float64
	// Detail explains the state in words (English), for anomaly conditions.
	Detail string
	// Verdict is the anomaly detector's verdict, so that messages can word
	// Detail in the recipient's language.
	Verdict *insight.Verdict
}

func (c Condition) params() insight.Params {
	return insight.Params{
		Season: insight.Season(c.Season), Sensitivity: insight.Sensitivity(c.Sensitivity), Direction: c.Direction,
		MinHistory: c.MinHistory, Consecutive: c.Consecutive, Suppress: c.spans,
	}
}

// series reads the table as a time series.
func (c Condition) series(t *Table) ([]insight.Point, error) {
	vi, ti := -1, -1
	for i, col := range t.Columns {
		switch col.Name {
		case c.Column:
			vi = i
		case c.TimeColumn:
			ti = i
		}
	}
	if vi < 0 || ti < 0 {
		return nil, ErrBadColumn
	}
	var pts []insight.Point
	for r := range t.Data[vi] {
		v, ok := toFloat(t.Data[vi][r])
		at, ok2 := insight.ParseTime(t.Data[ti][r])
		if ok && ok2 {
			pts = append(pts, insight.Point{T: at, V: v})
		}
	}
	if c.SkipLast && len(pts) > 0 {
		latest := 0
		for i, p := range pts {
			if p.T.After(pts[latest].T) {
				latest = i
			}
		}
		pts = append(pts[:latest], pts[latest+1:]...)
	}
	return pts, nil
}

func (c Condition) evaluateAnomaly(t *Table) (Outcome, error) {
	pts, err := c.series(t)
	if err != nil {
		return Outcome{}, err
	}
	if len(pts) == 0 {
		return Outcome{State: StateNoData}, nil
	}
	v, err := insight.Detect(pts, c.params())
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	out := Outcome{State: StateOK, Value: &v.Latest.V, Detail: v.Explanation, Verdict: &v}
	if v.Anomalous {
		out.State = StateFiring
	}
	return out, nil
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case int:
		return float64(x), true
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case float32:
		return float64(x), true
	case string: // decimals and large integers arrive as strings
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

// value aggregates the column; ok is false when there is nothing to compare.
func (c Condition) value(t *Table) (float64, bool, error) {
	idx := -1
	for i, col := range t.Columns {
		if col.Name == c.Column {
			idx = i
			break
		}
	}
	if idx < 0 {
		return 0, false, ErrBadColumn
	}
	var n int
	var sum, lo, hi, first float64
	for r, cell := range t.Data[idx] {
		f, ok := toFloat(cell)
		if !ok {
			continue
		}
		if r == 0 || n == 0 {
			first, lo, hi = f, f, f
		}
		if c.Aggregate == "first" && r > 0 {
			break
		}
		n++
		sum += f
		lo, hi = math.Min(lo, f), math.Max(hi, f)
	}
	if n == 0 {
		return 0, false, nil
	}
	switch c.Aggregate {
	case "sum":
		return sum, true, nil
	case "min":
		return lo, true, nil
	case "max":
		return hi, true, nil
	case "avg":
		return sum / float64(n), true, nil
	case "count":
		return float64(n), true, nil
	}
	return first, true, nil
}

// Evaluate computes the state for t. prev is the value of the previous
// evaluation, if any.
func (c Condition) Evaluate(t *Table, prev *float64) (Outcome, error) {
	if c.Kind == CondMissing {
		if t.rowCount() == 0 {
			return Outcome{State: StateNoData}, nil
		}
		return Outcome{State: StateOK}, nil
	}
	if c.Kind == CondAnomaly {
		return c.evaluateAnomaly(t)
	}
	v, ok, err := c.value(t)
	if err != nil {
		return Outcome{}, err
	}
	if !ok {
		return Outcome{State: StateNoData}, nil
	}
	out := Outcome{State: StateOK, Value: &v}
	switch c.Kind {
	case CondThreshold:
		x := *c.Value
		fire := false
		switch c.Op {
		case "gt":
			fire = v > x
		case "gte":
			fire = v >= x
		case "lt":
			fire = v < x
		case "lte":
			fire = v <= x
		case "eq":
			fire = v == x
		case "neq":
			fire = v != x
		}
		if fire {
			out.State = StateFiring
		}
	case CondChange:
		if prev == nil {
			return out, nil // baseline
		}
		var pct float64
		switch {
		case *prev == 0 && v == 0:
			pct = 0
		case *prev == 0:
			pct = math.Copysign(math.Inf(1), v)
		default:
			pct = (v - *prev) / math.Abs(*prev) * 100
		}
		up := pct >= *c.Percent && pct > 0
		down := -pct >= *c.Percent && pct < 0
		if (c.Direction == "increase" && up) || (c.Direction == "decrease" && down) || (c.Direction == "any" && (up || down)) {
			out.State = StateFiring
		}
	}
	return out, nil
}
