// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Limits of one driver analysis. They bound the cost: an analysis runs two
// queries per analysed dimension, each returning at most MaxValues+1 rows.
const (
	DefaultTopValues     = 5
	MaxTopValues         = 20
	DefaultMaxDimensions = 6
	MaxMaxDimensions     = 10
	DefaultMaxValues     = 500
	MaxMaxValues         = 5000
)

// Period is a half-open time range [From, To).
type Period struct{ From, To time.Time }

func (p Period) valid() bool { return !p.From.IsZero() && p.To.After(p.From) }

// DriverRequest asks why a metric changed between two periods.
type DriverRequest struct {
	// Measure is "model.name" of an additive measure (sum or count) or of a
	// ratio metric whose numerator and denominator are additive measures.
	Measure string
	// TimeDimension is "model.name" of the date or timestamp dimension the
	// periods apply to.
	TimeDimension     string
	Current, Previous Period
	// Dimensions to analyse. Empty means the model's own visible string and
	// boolean dimensions.
	Dimensions []string
	Filters    []*semantic.QueryFilter
	Segments   []string
	TimeZone   string

	// TopValues is how many values are listed per dimension; the rest are
	// summed as "other". MaxDimensions caps the dimensions analysed and
	// MaxValues the distinct values of a dimension; a dimension above it is
	// skipped, because partial data could not reconcile to the total.
	TopValues, MaxDimensions, MaxValues int
}

// Driver is the contribution of one dimension value to the change.
type Driver struct {
	Value string `json:"value"`
	// Previous and Current are the value's own metric in each period (for a
	// ratio its own rate); null when the value had no data.
	Previous *float64 `json:"previous"`
	Current  *float64 `json:"current"`
	// Change is the contribution to the metric's total change. Contributions
	// of all values, with "other", add up to the total change exactly.
	Change float64 `json:"change"`
	// Rate and Mix split Change for ratios; both are zero otherwise.
	Rate float64 `json:"rate"`
	Mix  float64 `json:"mix"`
	// Share is Change divided by the total change; zero when that is zero.
	Share float64 `json:"share"`

	exact *big.Rat
}

// DimensionDrivers lists the top contributions along one dimension.
type DimensionDrivers struct {
	Dimension string   `json:"dimension"`
	Label     string   `json:"label"`
	Values    int      `json:"values"`
	Drivers   []Driver `json:"drivers"`
	// Other sums the values not listed; nil when all are listed.
	Other *Driver `json:"other,omitempty"`
	// Concentration is the share of all absolute movement, up and down, that
	// the listed drivers account for. Dimensions are ranked by it.
	Concentration float64 `json:"concentration"`
}

// Skipped explains a dimension that was not analysed.
type Skipped struct {
	Dimension string `json:"dimension"`
	Reason    string `json:"reason"`
}

// DriverResult is the outcome of a driver analysis.
type DriverResult struct {
	Measure  string  `json:"measure"`
	Label    string  `json:"label"`
	Kind     string  `json:"kind"` // "additive" or "ratio"
	Previous float64 `json:"previous"`
	Current  float64 `json:"current"`
	Change   float64 `json:"change"`
	// ChangePercent is the relative change; nil when the previous value is 0.
	ChangePercent *float64           `json:"changePercent,omitempty"`
	Dimensions    []DimensionDrivers `json:"dimensions"`
	Skipped       []Skipped          `json:"skipped"`
	// Summary is a plain-language account in English.
	Summary string `json:"summary"`

	totalChange *big.Rat
}

// metricKind is how a metric decomposes.
type metricKind struct {
	ratio    bool
	num, den string // measure references; num only for additive
	label    string
}

func (r *DriverRequest) defaults() error {
	if r.TopValues <= 0 {
		r.TopValues = DefaultTopValues
	}
	if r.MaxDimensions <= 0 {
		r.MaxDimensions = DefaultMaxDimensions
	}
	if r.MaxValues <= 0 {
		r.MaxValues = DefaultMaxValues
	}
	if r.TopValues > MaxTopValues || r.MaxDimensions > MaxMaxDimensions || r.MaxValues > MaxMaxValues {
		return invalid("limits are at most %d top values, %d dimensions and %d values per dimension", MaxTopValues, MaxMaxDimensions, MaxMaxValues)
	}
	if !r.Current.valid() || !r.Previous.valid() {
		return invalid("both periods need a from before their to")
	}
	if r.Current.From.Before(r.Previous.To) && r.Previous.From.Before(r.Current.To) {
		return invalid("the periods must not overlap")
	}
	if r.TimeDimension == "" {
		return invalid("a time dimension is required")
	}
	return nil
}

// classify resolves the measure to something decomposable.
func classify(p *semantic.Project, ref string) (metricKind, error) {
	mod, name, ok := strings.Cut(ref, ".")
	if !ok {
		return metricKind{}, invalid("measure %q must be qualified as model.name", ref)
	}
	m := p.Model(mod)
	if m == nil {
		return metricKind{}, invalid("unknown model %q", mod)
	}
	if x := m.Measure(name); x != nil {
		if !x.Agg.Additive() {
			return metricKind{}, fmt.Errorf("%w: %q is a %s, only sums and counts decompose into contributions", ErrNotAnalysable, ref, x.Agg)
		}
		return metricKind{num: ref, label: labelOf(x.Label, name)}, nil
	}
	if x := m.Metric(name); x != nil {
		if x.Type != semantic.MetricRatio {
			return metricKind{}, fmt.Errorf("%w: %q is a %s metric, only ratio metrics can be analysed", ErrNotAnalysable, ref, x.Type)
		}
		num, den := qualify(mod, x.Numerator), qualify(mod, x.Denominator)
		for _, side := range []string{num, den} {
			sm, sn, _ := strings.Cut(side, ".")
			mm := p.Model(sm)
			if mm == nil || mm.Measure(sn) == nil || !mm.Measure(sn).Agg.Additive() {
				return metricKind{}, fmt.Errorf("%w: %q needs additive measures (sum or count) as numerator and denominator", ErrNotAnalysable, ref)
			}
		}
		return metricKind{ratio: true, num: num, den: den, label: labelOf(x.Label, name)}, nil
	}
	return metricKind{}, invalid("unknown measure %q", ref)
}

func qualify(model, ref string) string {
	if strings.Contains(ref, ".") {
		return ref
	}
	return model + "." + ref
}

func labelOf(label, name string) string {
	if label != "" {
		return label
	}
	return name
}

// candidates picks the dimensions to analyse when the request names none:
// the model's visible string and boolean dimensions. Personal data columns
// are never picked automatically.
func candidates(p *semantic.Project, measure, timeDim string) []string {
	mod, _, _ := strings.Cut(measure, ".")
	m := p.Model(mod)
	if m == nil {
		return nil
	}
	var out []string
	for _, d := range m.Dimensions {
		if d.Hidden || d.PII != semantic.PIINone || (d.Type != semantic.TypeString && d.Type != semantic.TypeBoolean) {
			continue
		}
		if ref := mod + "." + d.Name; ref != timeDim {
			out = append(out, ref)
		}
	}
	sort.Strings(out)
	return out
}

// Drivers ranks the dimension values that contributed most to the change of
// a metric between two periods.
func Drivers(ctx context.Context, p *semantic.Project, ex Executor, req DriverRequest) (*DriverResult, error) {
	if err := req.defaults(); err != nil {
		return nil, err
	}
	kind, err := classify(p, req.Measure)
	if err != nil {
		return nil, err
	}
	dims := req.Dimensions
	if len(dims) == 0 {
		dims = candidates(p, req.Measure, req.TimeDimension)
	}
	if len(dims) == 0 {
		return nil, invalid("the model has no dimension to analyse; name some")
	}
	res := &DriverResult{Measure: req.Measure, Label: kind.label, Kind: "additive", Dimensions: []DimensionDrivers{}, Skipped: []Skipped{}}
	if kind.ratio {
		res.Kind = "ratio"
	}
	seen := map[string]bool{}
	var denied error
	var tot *totals
	for _, dim := range dims {
		if seen[dim] {
			continue
		}
		seen[dim] = true
		if len(res.Dimensions) >= req.MaxDimensions {
			res.Skipped = append(res.Skipped, Skipped{dim, "dimension limit reached"})
			continue
		}
		if dm := lookupDim(p, dim); dm != nil && dm.PII != semantic.PIINone {
			res.Skipped = append(res.Skipped, Skipped{dim, "personal data"})
			continue
		}
		segs, reason, err := collect(ctx, ex, kind, &req, dim)
		if errors.Is(err, semantic.ErrPolicyDenied) {
			// A column the caller may not read is left out, not leaked
			// and not fatal; if nothing is left the denial is reported.
			denied = err
			res.Skipped = append(res.Skipped, Skipped{dim, "a data policy does not allow it"})
			continue
		}
		if err != nil {
			return nil, err
		}
		if reason != "" {
			res.Skipped = append(res.Skipped, Skipped{dim, reason})
			continue
		}
		dd, t, ok := decompose(kind, segs, &req, dim, dimLabel(p, dim))
		if !ok {
			res.Skipped = append(res.Skipped, Skipped{dim, "the ratio is undefined in a period (its denominator is zero)"})
			continue
		}
		if tot == nil {
			tot = t
		}
		res.Dimensions = append(res.Dimensions, dd)
	}
	if tot == nil {
		if denied != nil && len(res.Dimensions) == 0 {
			return nil, denied
		}
		if len(res.Skipped) > 0 && len(res.Dimensions) == 0 {
			return res.finish(nil), nil
		}
		return nil, invalid("nothing to analyse")
	}
	sort.SliceStable(res.Dimensions, func(i, j int) bool {
		if a, b := res.Dimensions[i].Concentration, res.Dimensions[j].Concentration; a != b {
			return a > b
		}
		return res.Dimensions[i].Dimension < res.Dimensions[j].Dimension
	})
	return res.finish(tot), nil
}

func lookupDim(p *semantic.Project, ref string) *semantic.Dimension {
	mod, name, _ := strings.Cut(ref, ".")
	if m := p.Model(mod); m != nil {
		return m.Dimension(name)
	}
	return nil
}

func dimLabel(p *semantic.Project, ref string) string {
	if d := lookupDim(p, ref); d != nil {
		return labelOf(d.Label, d.Name)
	}
	return ref
}

type totals struct{ prev, curr, change *big.Rat }

// finish fills the totals and the summary.
func (r *DriverResult) finish(t *totals) *DriverResult {
	if t == nil {
		r.Summary = "No dimension could be analysed."
		return r
	}
	r.Previous, r.Current, r.Change = toFloat(t.prev), toFloat(t.curr), toFloat(t.change)
	r.totalChange = t.change
	if t.prev.Sign() != 0 {
		pct := toFloat(new(big.Rat).Quo(t.change, new(big.Rat).Abs(t.prev))) * 100
		r.ChangePercent = &pct
	}
	r.Summary = summarise(r)
	return r
}

// collect queries both periods for one dimension and joins them by value.
// A non-empty reason means the dimension must be skipped.
func collect(ctx context.Context, ex Executor, kind metricKind, req *DriverRequest, dim string) ([]*segment, string, error) {
	measures := []string{kind.num}
	if kind.ratio {
		measures = append(measures, kind.den)
	}
	byKey := map[string]*segment{}
	var order []string
	for i, period := range []Period{req.Previous, req.Current} {
		q := &semantic.Query{
			Measures:   measures,
			Dimensions: []semantic.QueryDim{{Field: dim}},
			Filters:    append(append([]*semantic.QueryFilter{}, req.Filters...), periodFilters(req.TimeDimension, period)...),
			Segments:   req.Segments,
			Limit:      int64(req.MaxValues) + 1,
			TimeZone:   req.TimeZone,
		}
		tbl, err := ex.Run(ctx, q)
		if err != nil {
			return nil, "", err
		}
		if tbl.Rows() > req.MaxValues || tbl.Truncated {
			return nil, fmt.Sprintf("more than %d distinct values", req.MaxValues), nil
		}
		if tbl.Rows() == 0 {
			continue
		}
		if len(tbl.Data) != 1+len(measures) {
			return nil, "", fmt.Errorf("insight: query returned %d columns, expected %d", len(tbl.Data), 1+len(measures))
		}
		for row := 0; row < tbl.Rows(); row++ {
			key := keyOf(tbl.Data[0][row])
			s := byKey[key]
			if s == nil {
				s = newSeg(key)
				byKey[key] = s
				order = append(order, key)
			}
			num, err := ratOf(tbl.Data[1][row])
			if err != nil {
				return nil, "", err
			}
			target, den := &s.prevNum, &s.prevDen
			if i == 1 {
				target, den = &s.currNum, &s.currDen
			}
			*target = num
			if kind.ratio {
				if *den, err = ratOf(tbl.Data[2][row]); err != nil {
					return nil, "", err
				}
			}
		}
	}
	sort.Strings(order)
	out := make([]*segment, len(order))
	for i, k := range order {
		out[i] = byKey[k]
	}
	return out, "", nil
}

func periodFilters(dim string, p Period) []*semantic.QueryFilter {
	return []*semantic.QueryFilter{
		{Field: dim, Op: semantic.OpGte, Values: []any{p.From.UTC().Format(time.RFC3339)}},
		{Field: dim, Op: semantic.OpLt, Values: []any{p.To.UTC().Format(time.RFC3339)}},
	}
}

// decompose turns segments into the ranked drivers of one dimension.
func decompose(kind metricKind, segs []*segment, req *DriverRequest, dim, label string) (DimensionDrivers, *totals, bool) {
	var (
		effects []effect
		t       totals
	)
	if kind.ratio {
		e, p, c, ok := decomposeRatio(segs)
		if !ok {
			return DimensionDrivers{}, nil, false
		}
		effects, t = e, totals{prev: p, curr: c, change: new(big.Rat).Sub(c, p)}
	} else {
		var change *big.Rat
		effects, change = decomposeAdditive(segs)
		p, c := new(big.Rat), new(big.Rat)
		for _, s := range segs {
			p.Add(p, s.prevNum)
			c.Add(c, s.currNum)
		}
		t = totals{prev: p, curr: c, change: change}
	}
	rank(effects)
	dd := DimensionDrivers{Dimension: dim, Label: label, Values: len(effects), Drivers: []Driver{}}
	absAll, absShown := new(big.Rat), new(big.Rat)
	for _, e := range effects {
		absAll.Add(absAll, new(big.Rat).Abs(e.delta))
	}
	other := &Driver{Value: "other", exact: new(big.Rat)}
	otherRate, otherMix := new(big.Rat), new(big.Rat)
	for i, e := range effects {
		if i < req.TopValues {
			absShown.Add(absShown, new(big.Rat).Abs(e.delta))
			dd.Drivers = append(dd.Drivers, driverOf(e, &t))
			continue
		}
		other.exact.Add(other.exact, e.delta)
		if e.rate != nil {
			otherRate.Add(otherRate, e.rate)
			otherMix.Add(otherMix, e.mix)
		}
	}
	if len(effects) > req.TopValues {
		other.Change, other.Rate, other.Mix = toFloat(other.exact), toFloat(otherRate), toFloat(otherMix)
		other.Share = shareOf(other.exact, t.change)
		dd.Other = other
	}
	if absAll.Sign() > 0 {
		dd.Concentration = toFloat(new(big.Rat).Quo(absShown, absAll))
	} else {
		dd.Concentration = 1
	}
	return dd, &t, true
}

func driverOf(e effect, t *totals) Driver {
	d := Driver{Value: e.key, Change: toFloat(e.delta), Share: shareOf(e.delta, t.change), exact: e.delta}
	if e.prev != nil {
		v := toFloat(e.prev)
		d.Previous = &v
	}
	if e.curr != nil {
		v := toFloat(e.curr)
		d.Current = &v
	}
	if e.rate != nil {
		d.Rate, d.Mix = toFloat(e.rate), toFloat(e.mix)
	}
	return d
}

func shareOf(x, total *big.Rat) float64 {
	if total.Sign() == 0 {
		return 0
	}
	return toFloat(new(big.Rat).Quo(x, total))
}

// summarise writes the plain-language account.
func summarise(r *DriverResult) string {
	verb := "was unchanged at"
	switch {
	case r.Change > 0:
		verb = "rose"
	case r.Change < 0:
		verb = "fell"
	}
	var b strings.Builder
	if r.Change == 0 {
		fmt.Fprintf(&b, "%s %s %s.", r.Label, verb, formatNumber(r.Current))
	} else {
		fmt.Fprintf(&b, "%s %s", r.Label, verb)
		if r.ChangePercent != nil {
			fmt.Fprintf(&b, " %s%%", formatNumber(math.Abs(*r.ChangePercent)))
		}
		fmt.Fprintf(&b, " from %s to %s (%s).", formatNumber(r.Previous), formatNumber(r.Current), signed(r.Change))
	}
	if len(r.Dimensions) == 0 || r.Change == 0 {
		return b.String()
	}
	top := r.Dimensions[0]
	if len(top.Drivers) == 0 {
		return b.String()
	}
	d := top.Drivers[0]
	fmt.Fprintf(&b, " The largest driver is %s = %s, %s (%s%% of the change)", top.Label, d.Value, signed(d.Change), formatNumber(math.Abs(d.Share)*100))
	if r.Kind == "ratio" && (d.Rate != 0 || d.Mix != 0) {
		if math.Abs(d.Rate) >= math.Abs(d.Mix) {
			b.WriteString(", mostly a change in its own rate")
		} else {
			b.WriteString(", mostly a shift in mix toward or away from it")
		}
	}
	b.WriteString(".")
	return b.String()
}

func signed(v float64) string {
	if v > 0 {
		return "+" + formatNumber(v)
	}
	if v < 0 {
		return "−" + formatNumber(-v)
	}
	return "0"
}

// formatNumber renders v with up to three significant decimals and no
// trailing zeros: 12345.6789 becomes 12345.679, 0.5 stays 0.5.
// FormatNumber renders a number with at most three decimals and no trailing zeros.
func FormatNumber(v float64) string { return formatNumber(v) }

func formatNumber(v float64) string {
	s := fmt.Sprintf("%.3f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}
