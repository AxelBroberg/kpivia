// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestPeriods(t *testing.T) {
	stockholm, err := time.LoadLocation("Europe/Stockholm")
	if err != nil {
		t.Skip("no tzdata")
	}
	now := time.Date(2026, 12, 16, 7, 0, 0, 0, stockholm) // a Wednesday
	for _, c := range []struct {
		f                        Frequency
		curFrom, curTo, prevFrom string
	}{
		{Daily, "2026-12-15", "2026-12-16", "2026-12-14"},
		{Weekly, "2026-12-07", "2026-12-14", "2026-11-30"},
		{Monthly, "2026-11-01", "2026-12-01", "2026-10-01"},
	} {
		cur, prev := c.f.Periods(now, stockholm)
		got := []string{cur.From.Format(time.DateOnly), cur.To.Format(time.DateOnly), prev.From.Format(time.DateOnly)}
		if got[0] != c.curFrom || got[1] != c.curTo || got[2] != c.prevFrom || !prev.To.Equal(cur.From) {
			t.Errorf("%s: %v, previous ends %v", c.f, got, prev.To)
		}
		if cur.From.Location() != stockholm || cur.From.Hour() != 0 {
			t.Errorf("%s: period not cut in the zone: %v", c.f, cur.From)
		}
	}
	// On a Monday the week just ended is the one before today.
	mon := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	cur, _ := Weekly.Periods(mon, time.UTC)
	if cur.From.Format(time.DateOnly) != "2026-12-07" {
		t.Errorf("monday: %v", cur)
	}
}

func TestFrequencyOrder(t *testing.T) {
	if !Weekly.NoMoreOftenThan(Daily) || !Monthly.NoMoreOftenThan(Weekly) || Daily.NoMoreOftenThan(Weekly) || !Daily.NoMoreOftenThan(Daily) {
		t.Error("order")
	}
}

func TestSparkline(t *testing.T) {
	if got := Sparkline([]float64{1, 2, 3, 4, 5, 6, 7, 8}); got != "▁▂▃▄▅▆▇█" {
		t.Error(got)
	}
	if got := Sparkline([]float64{5, 5, 5}); got != "▅▅▅" {
		t.Error(got)
	}
	if Sparkline(nil) != "" {
		t.Error("empty")
	}
}

// digestExec answers the three query shapes of a digest.
func digestExec(cur, prev float64, denyDrivers bool) ExecutorFunc {
	return func(_ context.Context, q *semantic.Query) (*Table, error) {
		switch {
		case len(q.Dimensions) == 0:
			for _, f := range q.Filters {
				if f.Op == semantic.OpGte && f.Values[0] == "2026-12-07T00:00:00Z" {
					return &Table{Data: [][]any{{cur}}}, nil
				}
			}
			return &Table{Data: [][]any{{prev}}}, nil
		case q.Dimensions[0].Grain != "":
			return &Table{Data: [][]any{{"a", "b", "c", "d"}, {10.0, 12.0, prev, cur}}}, nil
		}
		if denyDrivers {
			return nil, errors.Join(semantic.ErrPolicyDenied, semantic.ErrInvalidQuery)
		}
		for _, f := range q.Filters {
			if f.Op == semantic.OpGte && f.Values[0] == "2026-12-07T00:00:00Z" {
				return &Table{Data: [][]any{{"north", "south"}, {cur - 20, 20.0}}}, nil
			}
		}
		return &Table{Data: [][]any{{"north", "south"}, {prev - 20, 20.0}}}, nil
	}
}

func digestRequest(measure string) DigestRequest {
	return DigestRequest{
		Measure: measure, TimeDimension: "orders.created_at", Frequency: Weekly,
		Now: time.Date(2026, 12, 16, 7, 0, 0, 0, time.UTC), Dimensions: []string{"orders.region"},
	}
}

func TestBuildDigest(t *testing.T) {
	d, err := BuildDigest(t.Context(), project(), digestExec(150, 100, false), digestRequest("orders.revenue"))
	if err != nil {
		t.Fatal(err)
	}
	if *d.Value != 150 || *d.PreviousValue != 100 || *d.Change != 50 || *d.ChangePercent != 50 {
		t.Fatalf("%+v", d)
	}
	if len(d.Series) != 4 || len(d.Drivers) != 1 || d.Drivers[0].Value != "north" || d.Drivers[0].Change != 50 {
		t.Fatalf("%+v", d)
	}
	text := d.Text()
	for _, want := range []string{"Revenue, 7 Dec – 13 Dec 2026", "Value: 150 (up 50, 50% on the previous week)", "Trend: ", "Region = north: +50"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

func TestDigestWithoutDriversOrData(t *testing.T) {
	// A distinct count does not decompose: the digest still has its numbers.
	d, err := BuildDigest(t.Context(), project(), digestExec(150, 100, false), digestRequest("orders.visitors"))
	if err != nil || len(d.Drivers) != 0 || *d.Change != 50 {
		t.Fatalf("%+v %v", d, err)
	}
	// Dimensions the subject may not read give no drivers, not an error.
	d, err = BuildDigest(t.Context(), project(), digestExec(150, 100, true), digestRequest("orders.revenue"))
	if err != nil || len(d.Drivers) != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	// No data at all.
	none := ExecutorFunc(func(context.Context, *semantic.Query) (*Table, error) { return &Table{Data: [][]any{{}}}, nil })
	d, err = BuildDigest(t.Context(), project(), none, digestRequest("orders.revenue"))
	if err != nil || d.Value != nil || !strings.Contains(d.Text(), "No data for this period.") {
		t.Fatalf("%+v %v", d, err)
	}
	// A NULL aggregate is no data too.
	null := ExecutorFunc(func(context.Context, *semantic.Query) (*Table, error) { return &Table{Data: [][]any{{nil}}}, nil })
	if d, _ := BuildDigest(t.Context(), project(), null, digestRequest("orders.revenue")); d.Value != nil {
		t.Errorf("%+v", d)
	}
}

func TestBuildDigestErrors(t *testing.T) {
	ex := digestExec(1, 1, false)
	bad := digestRequest("orders.revenue")
	bad.Frequency = "hourly"
	for _, r := range []DigestRequest{bad, digestRequest("revenue"), digestRequest("nope.revenue"), digestRequest("orders.nope")} {
		if _, err := BuildDigest(t.Context(), project(), ex, r); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%+v: %v", r, err)
		}
	}
	boom := errors.New("policy: denied")
	fail := ExecutorFunc(func(context.Context, *semantic.Query) (*Table, error) { return nil, boom })
	if _, err := BuildDigest(t.Context(), project(), fail, digestRequest("orders.revenue")); !errors.Is(err, boom) {
		t.Errorf("%v", err)
	}
}
