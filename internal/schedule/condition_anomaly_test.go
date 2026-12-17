// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/query"
)

// series returns a table of a daily metric with a weekly pattern, newest
// row first (the order must not matter), whose last day is bumped by bump.
func series(days int, bump float64) *Table {
	day0 := time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC)
	t := &Table{Columns: []query.Column{{Name: "day"}, {Name: "revenue"}}, Data: [][]any{{}, {}}}
	for i := days - 1; i >= 0; i-- {
		d := day0.AddDate(0, 0, i)
		v := 1000.0
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			v = 400
		}
		v += float64((i*37)%11-5) * 4
		if i == days-1 {
			v += bump
		}
		t.Data[0] = append(t.Data[0], d.Format(time.DateOnly))
		t.Data[1] = append(t.Data[1], v)
	}
	return t
}

func TestParseAnomalyCondition(t *testing.T) {
	ok := `{"kind":"anomaly","column":"revenue","timeColumn":"day","sensitivity":"high","direction":"any","season":"day_of_week","suppress":[{"from":"2026-12-24","to":"2026-12-26","label":"Christmas"}]}`
	if _, err := ParseCondition([]byte(ok)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"kind":"anomaly","timeColumn":"day"}`,
		`{"kind":"anomaly","column":"revenue"}`,
		`{"kind":"anomaly","column":"revenue","timeColumn":"day","sensitivity":"extreme"}`,
		`{"kind":"anomaly","column":"revenue","timeColumn":"day","season":"year"}`,
		`{"kind":"anomaly","column":"revenue","timeColumn":"day","direction":"up"}`,
		`{"kind":"anomaly","column":"revenue","timeColumn":"day","consecutive":11}`,
		`{"kind":"anomaly","column":"revenue","timeColumn":"day","suppress":[{"from":"x","to":"2026-01-01"}]}`,
		`{"kind":"anomaly","column":"revenue","timeColumn":"day","suppress":[{"from":"2026-02-01","to":"2026-01-01"}]}`,
		`{"kind":"anomaly","column":"revenue","timeColumn":"day","suppress":[{"from":"2026-01-01","to":"2026-01-02","label":"` + strings.Repeat("x", 101) + `"}]}`,
	} {
		if _, err := ParseCondition([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	many := `{"kind":"anomaly","column":"c","timeColumn":"d","suppress":[` + strings.Repeat(`{"from":"2026-01-01","to":"2026-01-02"},`, 50) + `{"from":"2026-01-01","to":"2026-01-02"}]}`
	if _, err := ParseCondition([]byte(many)); err == nil {
		t.Error("accepted 51 annotations")
	}
}

func TestEvaluateAnomaly(t *testing.T) {
	cond, err := ParseCondition([]byte(`{"kind":"anomaly","column":"revenue","timeColumn":"day"}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := cond.Evaluate(series(60, 0), nil)
	if err != nil || out.State != StateOK || out.Value == nil {
		t.Fatalf("%+v %v", out, err)
	}
	out, err = cond.Evaluate(series(60, 400), nil)
	if err != nil || out.State != StateFiring || !strings.Contains(out.Detail, "standard deviations above") {
		t.Fatalf("%+v %v", out, err)
	}
	msg := describe(allMsgs["en"], cond, out)
	if !strings.HasPrefix(msg, "revenue is unusual: ") || strings.HasSuffix(msg, ".") {
		t.Errorf("describe: %q", msg)
	}
	// Too little history is ok, with a reason, not a notice.
	out, _ = cond.Evaluate(series(8, 400), nil)
	if out.State != StateOK || !strings.Contains(out.Detail, "Not enough history") {
		t.Errorf("%+v", out)
	}
	// An empty result is no_data.
	empty := &Table{Columns: []query.Column{{Name: "day"}, {Name: "revenue"}}, Data: [][]any{{}, {}}}
	if out, _ := cond.Evaluate(empty, nil); out.State != StateNoData {
		t.Errorf("%+v", out)
	}
	// Missing columns are an error, not a silent pass.
	bad := &Table{Columns: []query.Column{{Name: "x"}}, Data: [][]any{{}}}
	if _, err := cond.Evaluate(bad, nil); err == nil {
		t.Error("missing columns accepted")
	}
}

func TestAnomalyAnnotationAndSkipLast(t *testing.T) {
	spiked := series(60, 400)
	last := spiked.Data[0][0].(string) // newest row first
	cond, _ := ParseCondition([]byte(`{"kind":"anomaly","column":"revenue","timeColumn":"day","suppress":[{"from":"` + last + `","to":"` + last + `","label":"Launch"}]}`))
	out, _ := cond.Evaluate(spiked, nil)
	if out.State != StateOK || !strings.Contains(out.Detail, "Launch") {
		t.Errorf("annotation: %+v", out)
	}
	// skipLast drops the newest day, so the spike is no longer the latest.
	skip, _ := ParseCondition([]byte(`{"kind":"anomaly","column":"revenue","timeColumn":"day","skipLast":true}`))
	if out, _ := skip.Evaluate(spiked, nil); out.State != StateOK {
		t.Errorf("skipLast: %+v", out)
	}
	// Timestamps work too.
	ts := series(60, 400)
	for i, v := range ts.Data[0] {
		ts.Data[0][i] = v.(string) + "T00:00:00Z"
	}
	plain, _ := ParseCondition([]byte(`{"kind":"anomaly","column":"revenue","timeColumn":"day"}`))
	if out, _ := plain.Evaluate(ts, nil); out.State != StateFiring {
		t.Errorf("timestamps: %+v", out)
	}
}
