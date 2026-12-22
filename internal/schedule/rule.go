// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Repeat units of a Rule.
const (
	RepeatDaily   = "daily"
	RepeatWeekly  = "weekly"
	RepeatMonthly = "monthly"
)

// LastDay as a month day, or as the week of a MonthWeekday, counts from the
// end of the month.
const LastDay = -1

// ErrEnded means a rule has no runs after the given time.
var ErrEnded = fmt.Errorf("%w: the schedule never runs after its end date", ErrInvalid)

const (
	maxTimes = 24
	maxEvery = 366
	// horizonDays bounds the search for the next run: longer than any gap a
	// valid rule can have (every 366 months, about 31 years).
	horizonDays = 32 * 366
	dateLayout  = "2006-01-02"
)

// MonthWeekday is, for example, the second Tuesday or the last Friday.
type MonthWeekday struct {
	Week    int `json:"week"`    // 1 to 4, or LastDay
	Weekday int `json:"weekday"` // 0 is Sunday
}

// Rule is a schedule that a cron expression cannot say: every N days, weeks
// or months, the last weekday of a month, a start and an end.
type Rule struct {
	Repeat string `json:"repeat"`
	// Every N days, weeks or months, counted from Start.
	Every int `json:"every"`
	// Times of day as HH:MM.
	Times    []string `json:"times"`
	Weekdays []int    `json:"weekdays,omitempty"` // weekly; 0 is Sunday
	// MonthDays are 1 to 31 or LastDay (monthly). A month without the day is
	// skipped.
	MonthDays    []int         `json:"monthDays,omitempty"`
	MonthWeekday *MonthWeekday `json:"monthWeekday,omitempty"`
	// Start and End are dates (YYYY-MM-DD); End is included.
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}

type clock struct{ hour, minute int }

// prepare checks r, fills in defaults and anchors "every N" to today.
func (r *Rule) prepare(tz string, now time.Time) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "Local" {
		return bad("unknown time zone %q", tz)
	}
	if r.Every == 0 {
		r.Every = 1
	}
	if r.Every < 1 || r.Every > maxEvery {
		return bad("repeat every 1 to %d", maxEvery)
	}
	times, err := r.clocks()
	if err != nil {
		return err
	}
	for i := 1; i < len(times); i++ {
		gap := (times[i].hour-times[i-1].hour)*60 + times[i].minute - times[i-1].minute
		if time.Duration(gap)*time.Minute < MinInterval {
			return bad("runs must be at least %s apart", MinInterval)
		}
	}
	switch r.Repeat {
	case RepeatDaily:
		r.Weekdays, r.MonthDays, r.MonthWeekday = nil, nil, nil
	case RepeatWeekly:
		r.MonthDays, r.MonthWeekday = nil, nil
		if len(r.Weekdays) == 0 || slices.ContainsFunc(r.Weekdays, func(d int) bool { return d < 0 || d > 6 }) {
			return bad("choose at least one weekday")
		}
	case RepeatMonthly:
		r.Weekdays = nil
		if w := r.MonthWeekday; w != nil {
			r.MonthDays = nil
			if (w.Week != LastDay && (w.Week < 1 || w.Week > 4)) || w.Weekday < 0 || w.Weekday > 6 {
				return bad("choose the first to fourth or last weekday of the month")
			}
		} else if len(r.MonthDays) == 0 || slices.ContainsFunc(r.MonthDays, func(d int) bool { return d != LastDay && (d < 1 || d > 31) }) {
			return bad("choose days of the month")
		}
	default:
		return bad("repeat must be daily, weekly or monthly")
	}
	for _, d := range []string{r.Start, r.End} {
		if d == "" {
			continue
		}
		if _, err := time.Parse(dateLayout, d); err != nil {
			return bad("dates are written YYYY-MM-DD")
		}
	}
	if r.Start == "" && r.Every > 1 {
		r.Start = now.In(loc).Format(dateLayout)
	}
	if r.Start != "" && r.End != "" && r.End < r.Start {
		return bad("the end date is before the start date")
	}
	return nil
}

func (r Rule) clocks() ([]clock, error) {
	if len(r.Times) == 0 || len(r.Times) > maxTimes {
		return nil, fmt.Errorf("%w: give 1 to %d times of day", ErrInvalid, maxTimes)
	}
	out := make([]clock, 0, len(r.Times))
	for _, s := range r.Times {
		t, err := time.Parse("15:04", s)
		if err != nil {
			return nil, fmt.Errorf("%w: times are written HH:MM", ErrInvalid)
		}
		out = append(out, clock{t.Hour(), t.Minute()})
	}
	slices.SortFunc(out, func(a, b clock) int { return (a.hour*60 + a.minute) - (b.hour*60 + b.minute) })
	return slices.Compact(out), nil
}

// next returns the first run after t.
func (r Rule) next(tz string, t time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: unknown time zone %q", ErrInvalid, tz)
	}
	times, err := r.clocks()
	if err != nil {
		return time.Time{}, err
	}
	// Calendar arithmetic happens on UTC midnights, so that a day is a day.
	date := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	local := t.In(loc)
	day := date(local.Date())
	var anchor time.Time
	if r.Start != "" {
		if anchor, err = time.Parse(dateLayout, r.Start); err != nil {
			return time.Time{}, fmt.Errorf("%w: invalid start date", ErrInvalid)
		}
		if anchor.After(day) {
			day = anchor
		}
	} else {
		anchor = day
	}
	for range horizonDays {
		if r.End != "" && day.Format(dateLayout) > r.End {
			return time.Time{}, ErrEnded
		}
		if r.matches(day, anchor) {
			y, m, d := day.Date()
			for _, c := range times {
				if at := time.Date(y, m, d, c.hour, c.minute, 0, 0, loc); at.After(t) {
					return at.UTC(), nil
				}
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return time.Time{}, fmt.Errorf("%w: the schedule never runs", ErrInvalid)
}

// matches reports whether the rule runs on day.
func (r Rule) matches(day, anchor time.Time) bool {
	every := max(r.Every, 1)
	switch r.Repeat {
	case RepeatDaily:
		return int(day.Sub(anchor).Hours()/24)%every == 0
	case RepeatWeekly:
		// Weeks start on Monday.
		monday := func(d time.Time) time.Time { return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7)) }
		weeks := int(monday(day).Sub(monday(anchor)).Hours() / (24 * 7))
		return weeks%every == 0 && slices.Contains(r.Weekdays, int(day.Weekday()))
	case RepeatMonthly:
		months := (day.Year()-anchor.Year())*12 + int(day.Month()) - int(anchor.Month())
		if months%every != 0 {
			return false
		}
		last := day.AddDate(0, 0, 1).Month() != day.Month()
		if w := r.MonthWeekday; w != nil {
			if int(day.Weekday()) != w.Weekday {
				return false
			}
			if w.Week == LastDay {
				return day.AddDate(0, 0, 7).Month() != day.Month()
			}
			return (day.Day()-1)/7+1 == w.Week
		}
		return slices.Contains(r.MonthDays, day.Day()) || (last && slices.Contains(r.MonthDays, LastDay))
	}
	return false
}

// NextRun returns the run after t of a stored schedule: its rule if it has
// one, else its cron expression.
func NextRun(cron string, rule []byte, tz string, t time.Time) (time.Time, error) {
	if len(rule) == 0 {
		return Next(cron, tz, t)
	}
	var r Rule
	if err := json.Unmarshal(rule, &r); err != nil {
		return time.Time{}, fmt.Errorf("%w: invalid schedule rule", ErrInvalid)
	}
	return r.next(tz, t)
}

// prepareSchedule checks the schedule of an input, which has a cron
// expression or a rule, completes the rule and returns the first run.
func prepareSchedule(cron string, rule *Rule, tz string, now time.Time) (time.Time, error) {
	if rule == nil {
		return Next(cron, tz, now)
	}
	if cron != "" {
		return time.Time{}, fmt.Errorf("%w: give a cron expression or a rule, not both", ErrInvalid)
	}
	if err := rule.prepare(tz, now); err != nil {
		return time.Time{}, err
	}
	return rule.next(tz, now)
}

// storedRule is a prepared rule as it is stored; nil for cron schedules.
func storedRule(r *Rule) []byte {
	if r == nil {
		return nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return nil // a Rule always marshals
	}
	return b
}

// parseRule reads a stored rule; nil if the schedule is a cron expression.
func parseRule(stored []byte) *Rule {
	var r Rule
	if len(stored) == 0 || json.Unmarshal(stored, &r) != nil {
		return nil
	}
	return &r
}

// advance returns the run that follows a due one. It reports whether the due
// run is still to be made: the last run of an ended rule is.
func advance(cron string, rule []byte, tz string, now time.Time) (next *time.Time, run bool, err error) {
	n, err := NextRun(cron, rule, tz, now)
	switch {
	case errors.Is(err, ErrEnded):
		return nil, true, nil
	case err != nil:
		return nil, false, err
	}
	return &n, true, nil
}
