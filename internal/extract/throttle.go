// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract

import (
	"context"
	"time"
)

// throttle limits how fast rows are read from a source.
type throttle struct {
	perSecond int
	start     time.Time
	rows      int64
}

func newThrottle(rowsPerSecond int) *throttle {
	return &throttle{perSecond: rowsPerSecond, start: time.Now()}
}

// wait sleeps long enough that the average rate stays at or below the limit.
func (t *throttle) wait(ctx context.Context, rows int) error {
	if t.perSecond <= 0 {
		return nil
	}
	t.rows += int64(rows)
	due := t.start.Add(time.Duration(float64(t.rows) / float64(t.perSecond) * float64(time.Second)))
	d := time.Until(due)
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
