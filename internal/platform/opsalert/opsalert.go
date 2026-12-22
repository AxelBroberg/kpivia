// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package opsalert summarises recent operational problems for administrators:
// background jobs that ran out of retries and scheduled reports that failed
// to deliver. It reads what River and the schedule module already store and
// groups problems by the item they concern. It never reports job arguments
// other than that item's ID, and never recipients.
//
// A problem stops being reported once an administrator dismisses it, or the
// same job for the same item succeeds: jobs.Client marks that on the
// discarded job, and for failures that predate the mark the item's own
// history (schema syncs, report runs, deliveries) is consulted.
package opsalert

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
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
	// Target is the ID of the item concerned (data source, extract,
	// schedule, ...); empty for jobs that concern no single item.
	Target string
	// Name is the item's name; empty when it no longer exists or is not
	// visible to the caller.
	Name  string
	Count int
	Last  time.Time
}

// failedJobs selects the unresolved discarded jobs since $1, with the ID of
// the item each concerns.
const failedJobs = `
	failed AS (
		SELECT j.id, j.kind, j.finalized_at, coalesce(CASE j.kind
			WHEN 'catalog.sync' THEN j.args->>'dataSourceId'
			WHEN 'extract.refresh' THEN j.args->>'extract_id'
			WHEN 'refresh.run' THEN j.args->>'job_id'
			WHEN 'alert.evaluate' THEN j.args->>'alert_id'
			WHEN 'follow.send' THEN j.args->>'follow_id'
			WHEN 'schedule.run' THEN r.subscription_id::text
		END, '') AS target
		FROM river_job j
		LEFT JOIN report_runs r ON j.kind = 'schedule.run' AND r.id::text = j.args->>'run_id'
		WHERE j.state = 'discarded' AND j.finalized_at >= $1
			AND NOT jsonb_exists(j.metadata, 'kpivia:resolved')
			AND NOT (j.kind = 'catalog.sync' AND EXISTS (
				SELECT 1 FROM catalog_syncs s
				WHERE s.data_source_id::text = j.args->>'dataSourceId'
					AND s.status = 'succeeded' AND s.finished_at > j.finalized_at))
			AND NOT (j.kind = 'schedule.run' AND EXISTS (
				SELECT 1 FROM report_runs n
				WHERE n.subscription_id = r.subscription_id
					AND n.status = 'succeeded' AND n.finished_at > j.finalized_at))
	)`

// failedDeliveries selects the unresolved failed report deliveries since $1:
// not dismissed, and the recipient has not been served since.
const failedDeliveries = `
	failed AS (
		SELECT d.id, r.subscription_id::text AS target, d.created_at
		FROM report_deliveries d JOIN report_runs r ON r.id = d.run_id
		WHERE d.status = 'failed' AND d.created_at >= $1 AND d.dismissed_at IS NULL
			AND NOT EXISTS (
				SELECT 1 FROM report_deliveries n
				WHERE n.recipient_id = d.recipient_id AND n.status = 'sent' AND n.created_at > d.created_at)
	)`

// Recent lists unresolved problems within Window: failed jobs first, then
// failed deliveries, each most recent first.
func Recent(ctx context.Context, db *pgxpool.Pool, now time.Time) ([]Alert, error) {
	since := now.Add(-Window)
	out, err := scan(ctx, db, "job_failed", `WITH `+failedJobs+`
		SELECT kind, target, CASE kind
				WHEN 'catalog.sync' THEN (SELECT name FROM data_sources WHERE id::text = target)
				WHEN 'extract.refresh' THEN (SELECT name FROM extract_definitions WHERE id::text = target)
				WHEN 'refresh.run' THEN (SELECT name FROM refresh_jobs WHERE id::text = target)
				WHEN 'alert.evaluate' THEN (SELECT name FROM alerts WHERE id::text = target)
				WHEN 'follow.send' THEN (SELECT name FROM metric_follows WHERE id::text = target)
				WHEN 'schedule.run' THEN (SELECT name FROM report_subscriptions WHERE id::text = target)
			END, count(*), max(finalized_at)
		FROM failed
		GROUP BY kind, target
		ORDER BY max(finalized_at) DESC`, since)
	if err != nil {
		return nil, fmt.Errorf("opsalert: jobs: %w", err)
	}
	deliveries, err := scan(ctx, db, "delivery_failed", `WITH `+failedDeliveries+`
		SELECT '', target, (SELECT name FROM report_subscriptions WHERE id::text = target),
			count(*), max(created_at)
		FROM failed
		GROUP BY target
		ORDER BY max(created_at) DESC`, since)
	if err != nil {
		return nil, fmt.Errorf("opsalert: deliveries: %w", err)
	}
	return append(out, deliveries...), nil
}

func scan(ctx context.Context, db *pgxpool.Pool, code, query string, since time.Time) ([]Alert, error) {
	rows, err := db.Query(ctx, query, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		a := Alert{Code: code}
		var name *string
		if err := rows.Scan(&a.Subject, &a.Target, &name, &a.Count, &a.Last); err != nil {
			return nil, err
		}
		if name != nil {
			a.Name = *name
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Dismiss hides the problem (code, subject, target) as far as it happened up
// to before, so that later failures are reported again. It returns how many
// failures it hid.
func Dismiss(ctx context.Context, db *pgxpool.Pool, now time.Time, code, subject, target string, before time.Time) (int64, error) {
	since := now.Add(-Window)
	var (
		tag pgconn.CommandTag
		err error
	)
	switch code {
	case "job_failed":
		tag, err = db.Exec(ctx, `WITH `+failedJobs+`
			UPDATE river_job SET metadata = metadata || '{"kpivia:resolved": "dismissed"}'::jsonb
			WHERE id IN (SELECT id FROM failed WHERE kind = $2 AND target = $3 AND finalized_at <= $4)`,
			since, subject, target, before)
	case "delivery_failed":
		tag, err = db.Exec(ctx, `WITH `+failedDeliveries+`
			UPDATE report_deliveries SET dismissed_at = now()
			WHERE id IN (SELECT id FROM failed WHERE target = $2 AND created_at <= $3)`,
			since, target, before)
	default:
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("opsalert: dismiss: %w", err)
	}
	return tag.RowsAffected(), nil
}
