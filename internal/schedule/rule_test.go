// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"errors"
	"testing"
	"time"
)

func TestRuleNext(t *testing.T) {
	// Tuesday 22 December 2026, 10:00 UTC (11:00 in Stockholm).
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	const tz = "Europe/Stockholm"
	for name, tc := range map[string]struct {
		rule Rule
		want []string // local times of the next runs
	}{
		"several times a day": {
			Rule{Repeat: RepeatDaily, Times: []string{"16:30", "08:00"}},
			[]string{"2026-12-22 16:30", "2026-12-23 08:00"},
		},
		"every third day": {
			Rule{Repeat: RepeatDaily, Every: 3, Times: []string{"08:00"}},
			[]string{"2026-12-25 08:00", "2026-12-28 08:00"},
		},
		"every other week on chosen days": {
			Rule{Repeat: RepeatWeekly, Every: 2, Weekdays: []int{1, 4}, Times: []string{"08:00"}},
			[]string{"2026-12-24 08:00", "2027-01-04 08:00", "2027-01-07 08:00"},
		},
		"last day of the month": {
			Rule{Repeat: RepeatMonthly, MonthDays: []int{LastDay}, Times: []string{"08:00"}},
			[]string{"2026-12-31 08:00", "2027-01-31 08:00", "2027-02-28 08:00"},
		},
		"a month without the day is skipped": {
			Rule{Repeat: RepeatMonthly, MonthDays: []int{30}, Times: []string{"08:00"}},
			[]string{"2026-12-30 08:00", "2027-01-30 08:00", "2027-03-30 08:00"},
		},
		"last Friday": {
			Rule{Repeat: RepeatMonthly, MonthWeekday: &MonthWeekday{Week: LastDay, Weekday: 5}, Times: []string{"08:00"}},
			[]string{"2026-12-25 08:00", "2027-01-29 08:00"},
		},
		"second Tuesday": {
			Rule{Repeat: RepeatMonthly, MonthWeekday: &MonthWeekday{Week: 2, Weekday: 2}, Times: []string{"08:00"}},
			[]string{"2027-01-12 08:00"},
		},
		"starts later": {
			Rule{Repeat: RepeatDaily, Start: "2027-02-01", Times: []string{"08:00"}},
			[]string{"2027-02-01 08:00"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := tc.rule
			if err := r.prepare(tz, now); err != nil {
				t.Fatal(err)
			}
			loc, _ := time.LoadLocation(tz)
			at := now
			for _, want := range tc.want {
				n, err := r.next(tz, at)
				if err != nil {
					t.Fatal(err)
				}
				if got := n.In(loc).Format("2006-01-02 15:04"); got != want {
					t.Fatalf("got %s, want %s", got, want)
				}
				at = n
			}
		})
	}
}

func TestRuleEndAndInvalid(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	r := Rule{Repeat: RepeatDaily, End: "2026-12-22", Times: []string{"23:00"}}
	if err := r.prepare("UTC", now); err != nil {
		t.Fatal(err)
	}
	last, err := r.next("UTC", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.next("UTC", last); !errors.Is(err, ErrEnded) {
		t.Fatalf("after the end: %v", err)
	}
	// The due run of an ended rule is still made.
	next, run, err := advance("", []byte(`{"repeat":"daily","every":1,"times":["23:00"],"end":"2026-12-22"}`), "UTC", last)
	if next != nil || !run || err != nil {
		t.Fatalf("advance: %v %v %v", next, run, err)
	}
	for _, bad := range []Rule{
		{Repeat: "yearly", Times: []string{"08:00"}},
		{Repeat: RepeatDaily},
		{Repeat: RepeatDaily, Times: []string{"8 o'clock"}},
		{Repeat: RepeatDaily, Times: []string{"08:00", "08:02"}},
		{Repeat: RepeatWeekly, Times: []string{"08:00"}},
		{Repeat: RepeatMonthly, Times: []string{"08:00"}, MonthDays: []int{32}},
		{Repeat: RepeatDaily, Times: []string{"08:00"}, Start: "2027-01-02", End: "2027-01-01"},
	} {
		if err := bad.prepare("UTC", now); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}
