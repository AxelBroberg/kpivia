// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
)

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// MinInterval is the shortest allowed gap between two runs of a schedule.
const MinInterval = 5 * time.Minute

// Next returns the first run of the five-field cron expression spec after t,
// evaluated in the IANA time zone tz.
func Next(spec, tz string, t time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "Local" {
		return time.Time{}, fmt.Errorf("%w: unknown time zone %q", ErrInvalid, tz)
	}
	s, err := cronParser.Parse(spec)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: cron expression: %w", ErrInvalid, err)
	}
	n := s.Next(t.In(loc))
	if n.IsZero() {
		return time.Time{}, fmt.Errorf("%w: the schedule never runs", ErrInvalid)
	}
	// Reject schedules denser than MinInterval.
	if n2 := s.Next(n); n2.Sub(n) < MinInterval {
		return time.Time{}, fmt.Errorf("%w: runs must be at least %s apart", ErrInvalid, MinInterval)
	}
	return n.UTC(), nil
}
