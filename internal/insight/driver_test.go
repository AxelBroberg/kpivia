// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"context"
	"errors"
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func project() *semantic.Project {
	return &semantic.Project{Version: 1, Models: []*semantic.Model{{
		Name: "orders",
		Dimensions: []*semantic.Dimension{
			{Name: "created_at", Type: semantic.TypeTimestamp},
			{Name: "region", Label: "Region", Type: semantic.TypeString},
			{Name: "channel", Type: semantic.TypeString},
			{Name: "email", Type: semantic.TypeString, PII: semantic.PIIEmail},
			{Name: "internal", Type: semantic.TypeString, Hidden: true},
		},
		Measures: []*semantic.Measure{
			{Name: "revenue", Label: "Revenue", Agg: semantic.AggSum, Column: "amount"},
			{Name: "orders", Agg: semantic.AggCount},
			{Name: "visitors", Agg: semantic.AggCountDistinct, Column: "visitor"},
			{Name: "returned", Agg: semantic.AggSum, Column: "returned"},
		},
		Metrics: []*semantic.Metric{
			{Name: "return_rate", Label: "Return rate", Type: semantic.MetricRatio, Numerator: "returned", Denominator: "orders"},
			{Name: "bad_ratio", Type: semantic.MetricRatio, Numerator: "revenue", Denominator: "visitors"},
			{Name: "derived", Type: semantic.MetricDerived, Expr: "${revenue} * 2"},
		},
	}}}
}

var (
	t0   = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	prev = Period{t0, t0.AddDate(0, 1, 0)}
	curr = Period{t0.AddDate(0, 1, 0), t0.AddDate(0, 2, 0)}
)

// fake serves rows[dimension][period] = key -> values for the query's measures.
type fake struct {
	rows  map[string][2]map[string][]any
	calls int
}

func (f *fake) Run(_ context.Context, q *semantic.Query) (*Table, error) {
	f.calls++
	dim := q.Dimensions[0].Field
	period := 1
	for _, flt := range q.Filters {
		if flt.Field == "orders.created_at" && flt.Op == semantic.OpGte && flt.Values[0] == prev.From.Format(time.RFC3339) {
			period = 0
		}
	}
	src := f.rows[dim][period]
	t := &Table{Data: make([][]any, 1+len(q.Measures))}
	for k, vals := range src {
		t.Data[0] = append(t.Data[0], k)
		for i, v := range vals {
			t.Data[1+i] = append(t.Data[1+i], v)
		}
	}
	return t, nil
}

func mustDrivers(t *testing.T, f Executor, req DriverRequest) *DriverResult {
	t.Helper()
	req.TimeDimension = "orders.created_at"
	req.Previous, req.Current = prev, curr
	r, err := Drivers(t.Context(), project(), f, req)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAdditiveDrivers(t *testing.T) {
	f := &fake{rows: map[string][2]map[string][]any{
		"orders.region": {
			{"north": {100.0}, "south": {50.0}, "west": {30.0}},
			{"north": {160.0}, "south": {40.0}, "east": {20.0}},
		},
	}}
	r := mustDrivers(t, f, DriverRequest{Measure: "orders.revenue", Dimensions: []string{"orders.region"}})
	if r.Previous != 180 || r.Current != 220 || r.Change != 40 {
		t.Fatalf("totals %v %v %v", r.Previous, r.Current, r.Change)
	}
	if r.ChangePercent == nil || int(*r.ChangePercent*10) != 222 {
		t.Fatalf("percent %v", r.ChangePercent)
	}
	d := r.Dimensions[0]
	want := []struct {
		v string
		c float64
	}{{"north", 60}, {"west", -30}, {"south", -10}, {"east", 20}}
	// ranked by absolute contribution: north 60, west 30, east 20, south 10
	want[2], want[3] = want[3], want[2]
	want[2].c, want[3].c = 20, -10
	want[2].v, want[3].v = "east", "south"
	for i, w := range want {
		if d.Drivers[i].Value != w.v || d.Drivers[i].Change != w.c {
			t.Errorf("driver %d = %+v, want %v %v", i, d.Drivers[i], w.v, w.c)
		}
	}
	if d.Drivers[0].Share != 1.5 {
		t.Errorf("share %v", d.Drivers[0].Share)
	}
	if !strings.Contains(r.Summary, "Revenue rose 22.222% from 180 to 220 (+40)") || !strings.Contains(r.Summary, "Region = north") {
		t.Errorf("summary: %s", r.Summary)
	}
}

func TestOtherBucketReconciles(t *testing.T) {
	a, b := map[string][]any{}, map[string][]any{}
	for i, k := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		a[k] = []any{float64(10 * (i + 1))}
		b[k] = []any{float64(10*(i+1) + (i%3-1)*(i+1))}
	}
	f := &fake{rows: map[string][2]map[string][]any{"orders.region": {a, b}}}
	r := mustDrivers(t, f, DriverRequest{Measure: "orders.revenue", Dimensions: []string{"orders.region"}, TopValues: 3})
	d := r.Dimensions[0]
	if len(d.Drivers) != 3 || d.Other == nil {
		t.Fatalf("drivers %d other %v", len(d.Drivers), d.Other)
	}
	sum := new(big.Rat)
	for _, x := range d.Drivers {
		sum.Add(sum, x.exact)
	}
	sum.Add(sum, d.Other.exact)
	if sum.Cmp(r.totalChange) != 0 {
		t.Fatalf("contributions %v != total %v", sum, r.totalChange)
	}
}

func TestRatioDecompositionReconcilesExactly(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		var segs []*segment
		for i := range 1 + rng.IntN(8) {
			s := newSeg(string(rune('a' + i)))
			if rng.IntN(5) > 0 { // present before
				s.prevDen = big.NewRat(int64(1+rng.IntN(1000)), int64(1+rng.IntN(7)))
				s.prevNum = big.NewRat(int64(rng.IntN(500)), int64(1+rng.IntN(7)))
			}
			if rng.IntN(5) > 0 {
				s.currDen = big.NewRat(int64(1+rng.IntN(1000)), int64(1+rng.IntN(7)))
				s.currNum = big.NewRat(int64(rng.IntN(500)), int64(1+rng.IntN(7)))
			}
			segs = append(segs, s)
		}
		effects, r0, r1, ok := decomposeRatio(segs)
		if !ok {
			continue
		}
		sum := new(big.Rat)
		for _, e := range effects {
			if new(big.Rat).Add(e.rate, e.mix).Cmp(e.delta) != 0 {
				t.Fatal("rate+mix != delta")
			}
			sum.Add(sum, e.delta)
		}
		if sum.Cmp(new(big.Rat).Sub(r1, r0)) != 0 {
			t.Fatalf("sum %v != %v", sum, new(big.Rat).Sub(r1, r0))
		}
	}
}

func TestRatioDrivers(t *testing.T) {
	// North's return rate worsens, south shrinks in weight.
	f := &fake{rows: map[string][2]map[string][]any{
		"orders.region": {
			{"north": {10.0, 100.0}, "south": {5.0, 100.0}},
			{"north": {30.0, 100.0}, "south": {2.0, 50.0}},
		},
	}}
	r := mustDrivers(t, f, DriverRequest{Measure: "orders.return_rate", Dimensions: []string{"orders.region"}})
	if r.Kind != "ratio" || r.Previous != 0.075 || r.Current != 32.0/150 {
		t.Fatalf("%+v", r)
	}
	top := r.Dimensions[0].Drivers[0]
	if top.Value != "north" || top.Rate <= top.Mix {
		t.Fatalf("top driver %+v", top)
	}
	if !strings.Contains(r.Summary, "mostly a change in its own rate") {
		t.Error(r.Summary)
	}
}

func TestRatioUndefinedDenominatorIsSkipped(t *testing.T) {
	f := &fake{rows: map[string][2]map[string][]any{"orders.region": {{}, {"north": {1.0, 5.0}}}}}
	r := mustDrivers(t, f, DriverRequest{Measure: "orders.return_rate", Dimensions: []string{"orders.region"}})
	if len(r.Dimensions) != 0 || len(r.Skipped) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestNotAnalysable(t *testing.T) {
	for _, m := range []string{"orders.visitors", "orders.bad_ratio", "orders.derived"} {
		_, err := Drivers(t.Context(), project(), &fake{}, DriverRequest{
			Measure: m, TimeDimension: "orders.created_at", Previous: prev, Current: curr, Dimensions: []string{"orders.region"},
		})
		if !errors.Is(err, ErrNotAnalysable) {
			t.Errorf("%s: %v", m, err)
		}
	}
}

func TestInvalidRequests(t *testing.T) {
	base := DriverRequest{Measure: "orders.revenue", TimeDimension: "orders.created_at", Previous: prev, Current: curr}
	overlap := base
	overlap.Current = Period{prev.From.Add(time.Hour), prev.To.Add(time.Hour)}
	inverted := base
	inverted.Previous = Period{prev.To, prev.From}
	huge := base
	huge.MaxValues = MaxMaxValues + 1
	unknown := base
	unknown.Measure = "orders.nope"
	for name, r := range map[string]DriverRequest{"overlap": overlap, "inverted": inverted, "huge": huge, "unknown": unknown} {
		if _, err := Drivers(t.Context(), project(), &fake{}, r); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDefaultDimensionsSkipPersonalAndHidden(t *testing.T) {
	got := candidates(project(), "orders.revenue", "orders.created_at")
	if len(got) != 2 || got[0] != "orders.channel" || got[1] != "orders.region" {
		t.Fatalf("%v", got)
	}
	// an explicitly named personal-data dimension is refused too
	f := &fake{rows: map[string][2]map[string][]any{"orders.region": {{"a": {1.0}}, {"a": {2.0}}}}}
	r := mustDrivers(t, f, DriverRequest{Measure: "orders.revenue", Dimensions: []string{"orders.email", "orders.region"}})
	if len(r.Skipped) != 1 || r.Skipped[0].Reason != "personal data" || len(r.Dimensions) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestCardinalityLimitAndDimensionLimit(t *testing.T) {
	many := map[string][]any{}
	for i := range 11 {
		many[string(rune('a'+i))] = []any{1.0}
	}
	f := &fake{rows: map[string][2]map[string][]any{
		"orders.region":  {many, many},
		"orders.channel": {{"x": {1.0}}, {"x": {3.0}}},
	}}
	r := mustDrivers(t, f, DriverRequest{Measure: "orders.revenue", Dimensions: []string{"orders.region", "orders.channel"}, MaxValues: 10})
	if len(r.Dimensions) != 1 || r.Dimensions[0].Dimension != "orders.channel" || len(r.Skipped) != 1 {
		t.Fatalf("%+v", r)
	}
	f = &fake{rows: map[string][2]map[string][]any{
		"orders.region":  {{"x": {1.0}}, {"x": {3.0}}},
		"orders.channel": {{"x": {1.0}}, {"x": {3.0}}},
	}}
	r = mustDrivers(t, f, DriverRequest{Measure: "orders.revenue", MaxDimensions: 1})
	if len(r.Dimensions) != 1 || len(r.Skipped) != 1 || f.calls != 2 {
		t.Fatalf("calls %d %+v", f.calls, r)
	}
}

func TestQueriesCarryPeriodsFiltersAndLimit(t *testing.T) {
	var seen []*semantic.Query
	ex := ExecutorFunc(func(_ context.Context, q *semantic.Query) (*Table, error) {
		seen = append(seen, q)
		return &Table{Data: [][]any{{"a"}, {1.0}}}, nil
	})
	user := &semantic.QueryFilter{Field: "orders.channel", Op: semantic.OpEq, Values: []any{"web"}}
	mustDrivers(t, ex, DriverRequest{Measure: "orders.revenue", Dimensions: []string{"orders.region"}, Filters: []*semantic.QueryFilter{user}, Segments: []string{"orders.paid"}, TimeZone: "Europe/Stockholm", MaxValues: 50})
	if len(seen) != 2 {
		t.Fatalf("%d queries", len(seen))
	}
	for _, q := range seen {
		if q.Limit != 51 || len(q.Filters) != 3 || q.Filters[0] != user || q.Segments[0] != "orders.paid" || q.TimeZone != "Europe/Stockholm" {
			t.Errorf("%+v", q)
		}
	}
	if seen[0].Filters[1].Values[0] != prev.From.Format(time.RFC3339) || seen[1].Filters[2].Values[0] != curr.To.Format(time.RFC3339) {
		t.Errorf("periods %+v %+v", seen[0].Filters, seen[1].Filters)
	}
}

func TestExecutorErrorPropagates(t *testing.T) {
	boom := errors.New("policy denied")
	ex := ExecutorFunc(func(context.Context, *semantic.Query) (*Table, error) { return nil, boom })
	_, err := Drivers(t.Context(), project(), ex, DriverRequest{Measure: "orders.revenue", TimeDimension: "orders.created_at", Previous: prev, Current: curr, Dimensions: []string{"orders.region"}})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
}

func TestRatOf(t *testing.T) {
	for in, want := range map[any]string{nil: "0", int64(3): "3", 0.5: "1/2", "12.50": "25/2"} {
		r, err := ratOf(in)
		if err != nil || r.RatString() != want {
			t.Errorf("%v: %v %v", in, r, err)
		}
	}
	for _, bad := range []any{"NaN", "abc", true} {
		if _, err := ratOf(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestPolicyDeniedDimensionIsSkippedNotLeaked(t *testing.T) {
	ok := &fake{rows: map[string][2]map[string][]any{"orders.region": {{"a": {1.0}}, {"a": {3.0}}}}}
	ex := ExecutorFunc(func(ctx context.Context, q *semantic.Query) (*Table, error) {
		if q.Dimensions[0].Field == "orders.channel" {
			return nil, errors.Join(semantic.ErrPolicyDenied, semantic.ErrInvalidQuery)
		}
		return ok.Run(ctx, q)
	})
	r := mustDrivers(t, ex, DriverRequest{Measure: "orders.revenue", Dimensions: []string{"orders.channel", "orders.region"}})
	if len(r.Dimensions) != 1 || r.Dimensions[0].Dimension != "orders.region" || len(r.Skipped) != 1 || r.Skipped[0].Dimension != "orders.channel" {
		t.Fatalf("%+v", r)
	}
	// Nothing readable at all: report the denial instead of an empty answer.
	deny := ExecutorFunc(func(context.Context, *semantic.Query) (*Table, error) {
		return nil, errors.Join(semantic.ErrPolicyDenied, semantic.ErrInvalidQuery)
	})
	_, err := Drivers(t.Context(), project(), deny, DriverRequest{Measure: "orders.revenue", TimeDimension: "orders.created_at", Previous: prev, Current: curr, Dimensions: []string{"orders.region"}})
	if !errors.Is(err, semantic.ErrPolicyDenied) {
		t.Fatal(err)
	}
}
