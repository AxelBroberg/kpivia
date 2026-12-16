// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/query"
)

func tbl(vals ...any) *Table {
	return &Table{Columns: []query.Column{{Name: "v"}}, Data: [][]any{vals}}
}

func f(v float64) *float64 { return &v }

func TestParseCondition(t *testing.T) {
	for _, bad := range []string{
		`{}`, `{"kind":"x"}`, `{"kind":"threshold","op":"gt","value":1}`, `{"kind":"threshold","column":"v","op":"zz","value":1}`,
		`{"kind":"threshold","column":"v","op":"gt"}`, `{"kind":"change","column":"v","direction":"up","percent":1}`,
		`{"kind":"change","column":"v","direction":"any","percent":-1}`, `{"kind":"threshold","column":"v","op":"gt","value":1,"aggregate":"median"}`, `nope`,
	} {
		if _, err := ParseCondition([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if _, err := ParseCondition([]byte(`{"kind":"missing"}`)); err != nil {
		t.Error(err)
	}
}

func TestEvaluate(t *testing.T) {
	th := func(agg, op string, v float64) Condition {
		return Condition{Kind: CondThreshold, Column: "v", Aggregate: agg, Op: op, Value: f(v)}
	}
	ch := func(dir string, pct float64) Condition {
		return Condition{Kind: CondChange, Column: "v", Aggregate: "first", Direction: dir, Percent: f(pct)}
	}
	for _, c := range []struct {
		name string
		cond Condition
		t    *Table
		prev *float64
		want string
		val  float64
	}{
		{"first gt fires", th("first", "gt", 5), tbl(int64(6), int64(1)), nil, StateFiring, 6},
		{"first ok", th("first", "gt", 5), tbl(int64(4), int64(100)), nil, StateOK, 4},
		{"sum lt fires on strings", th("sum", "lt", 100), tbl("40.5", "10"), nil, StateFiring, 50.5},
		{"max", th("max", "gte", 9), tbl(1.5, 9.0), nil, StateFiring, 9},
		{"avg skips null", th("avg", "eq", 2), tbl(nil, int64(1), int64(3)), nil, StateFiring, 2},
		{"count ignores null", th("count", "gt", 1), tbl(nil, int64(1), int64(3)), nil, StateFiring, 2},
		{"empty is no_data", th("sum", "lt", 100), tbl(), nil, StateNoData, 0},
		{"all null is no_data", th("sum", "lt", 100), tbl(nil, nil), nil, StateNoData, 0},
		{"change baseline", ch("any", 10), tbl(int64(50)), nil, StateOK, 50},
		{"change drop fires", ch("decrease", 20), tbl(int64(70)), f(100), StateFiring, 70},
		{"change small drop ok", ch("decrease", 20), tbl(int64(90)), f(100), StateOK, 90},
		{"change rise not decrease", ch("decrease", 20), tbl(int64(150)), f(100), StateOK, 150},
		{"change any up", ch("any", 20), tbl(int64(150)), f(100), StateFiring, 150},
		{"from zero", ch("increase", 50), tbl(int64(1)), f(0), StateFiring, 1},
		{"zero to zero", ch("any", 1), tbl(int64(0)), f(0), StateOK, 0},
	} {
		got, err := c.cond.Evaluate(c.t, c.prev)
		if err != nil || got.State != c.want {
			t.Errorf("%s: %+v, %v; want %s", c.name, got, err, c.want)
			continue
		}
		if c.want != StateNoData && (got.Value == nil || *got.Value != c.val) {
			t.Errorf("%s: value %v, want %v", c.name, got.Value, c.val)
		}
	}
	if o, _ := (Condition{Kind: CondMissing}).Evaluate(tbl(), nil); o.State != StateNoData {
		t.Errorf("missing empty = %s", o.State)
	}
	if o, _ := (Condition{Kind: CondMissing}).Evaluate(tbl(int64(1)), nil); o.State != StateOK {
		t.Errorf("missing with rows = %s", o.State)
	}
	if _, err := (Condition{Kind: CondThreshold, Column: "nope", Op: "gt", Value: f(1)}).Evaluate(tbl(int64(1)), nil); err == nil {
		t.Error("unknown column accepted")
	}
}

func TestDecideNotice(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ago := func(m int) *time.Time { x := now.Add(-time.Duration(m) * time.Minute); return &x }
	for _, c := range []struct {
		name                        string
		state, notified             string
		at                          *time.Time
		snoozed                     bool
		repeat                      int
		recovery                    bool
		send, suppressed, setSilent bool
	}{
		{"ok stays ok", StateOK, StateOK, nil, false, 0, true, false, false, false},
		{"fires", StateFiring, StateOK, nil, false, 0, true, true, false, false},
		{"fires snoozed", StateFiring, StateOK, nil, true, 0, true, false, true, false},
		{"still firing", StateFiring, StateFiring, ago(500), false, 0, true, false, false, false},
		{"repeat due", StateFiring, StateFiring, ago(61), false, 60, true, true, false, false},
		{"repeat not due", StateFiring, StateFiring, ago(10), false, 60, true, false, false, false},
		{"no data repeats never", StateNoData, StateNoData, ago(999), false, 60, true, false, false, false},
		{"firing to no_data", StateNoData, StateFiring, ago(5), false, 0, true, true, false, false},
		{"recovery", StateOK, StateFiring, ago(5), false, 0, true, true, false, false},
		{"recovery silent", StateOK, StateFiring, ago(5), false, 0, false, false, false, true},
	} {
		got := decideNotice(c.state, c.notified, c.at, now, c.snoozed, c.repeat, c.recovery)
		if got.Send != c.send || got.Suppressed != c.suppressed || got.SetSilent != c.setSilent {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
