// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package opsalert summarises recent operational problems for administrators:
// background jobs that ran out of retries and scheduled reports that failed
// to deliver. It reads what River and the schedule module already store, so
// it needs no tables of its own, and it reports counts and kinds only, never
// job arguments or recipients.
package opsalert

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Window is how far back problems are reported.
const Window = 7 * 24 * time.Hour

// Alert is one kind of recent problem.
type Alert struct {
	// Code is a stable identifier: "job_failed" or "delivery_failed".
	Code string
	// Subject names the job kind for "job_failed"; empty otherwise.
	Subject string
	Count   int
	Last    time.Time
}

// Recent lists problems within Window, most recent first per code.
func Recent(ctx context.Context, db *pgxpool.Pool, now time.Time) ([]Alert, error) {
	since := now.Add(-Window)
	var out []Alert

	rows, err := db.Query(ctx, `
		SELECT kind, count(*), max(finalized_at)
		FROM river_job
		WHERE state = 'discarded' AND finalized_at >= $1
		GROUP BY kind
		ORDER BY max(finalized_at) DESC`, since)
	if err != nil {
		return nil, fmt.Errorf("opsalert: jobs: %w", err)
	}
	for rows.Next() {
		a := Alert{Code: "job_failed"}
		if err := rows.Scan(&a.Subject, &a.Count, &a.Last); err != nil {
			rows.Close()
			return nil, fmt.Errorf("opsalert: jobs: %w", err)
		}
		out = append(out, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("opsalert: jobs: %w", err)
	}

	var n int
	var last *time.Time
	if err := db.QueryRow(ctx, `
		SELECT count(*), max(created_at) FROM report_deliveries
		WHERE status = 'failed' AND created_at >= $1`, since).Scan(&n, &last); err != nil {
		return nil, fmt.Errorf("opsalert: deliveries: %w", err)
	}
	if n > 0 && last != nil {
		out = append(out, Alert{Code: "delivery_failed", Count: n, Last: *last})
	}
	return out, nil
}
