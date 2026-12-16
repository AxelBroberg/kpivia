package schedule

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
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
)

// Condition says when an alert fires.
//
//	{"kind":"threshold","column":"revenue","aggregate":"sum","op":"lt","value":1000}
//	{"kind":"change","column":"orders","aggregate":"first","direction":"decrease","percent":20}
//	{"kind":"missing"}
//
// threshold compares the aggregated column with value; change compares it with
// the previous evaluation (the first evaluation only records the baseline);
// missing never fires, it only reports no_data when the result is empty. Any
// kind reports no_data when the result has no rows or the value is NULL.
type Condition struct {
	Kind      string   `json:"kind"`
	Column    string   `json:"column,omitempty"`
	Aggregate string   `json:"aggregate,omitempty"` // first (default), sum, min, max, avg, count
	Op        string   `json:"op,omitempty"`        // gt, gte, lt, lte, eq, neq
	Value     *float64 `json:"value,omitempty"`
	Direction string   `json:"direction,omitempty"` // increase, decrease, any
	Percent   *float64 `json:"percent,omitempty"`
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
	case CondMissing:
	default:
		return c, fmt.Errorf("%w: condition kind must be threshold, change or missing", ErrInvalid)
	}
	return c, nil
}

// ErrBadColumn means the condition's column is not in the result.
var ErrBadColumn = fmt.Errorf("%w: the condition's column is not in the result", ErrInvalid)

// Outcome is the result of evaluating a condition.
type Outcome struct {
	State string
	Value *float64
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
