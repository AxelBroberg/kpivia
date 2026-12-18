// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package licenseadmin

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

const day = 24 * time.Hour

// stage names how close a license is to the end, or "" when it is far off.
// The warnings are 30, 14, 7 and 1 days before expiry, then the expiry itself
// and the end of the grace period, when paid features switch off.
func stage(s license.Snapshot, now time.Time) string {
	if s.LicenseID == "" || s.Expires.IsZero() {
		return ""
	}
	left := s.Expires.Sub(now)
	switch {
	case now.After(s.GraceEnds):
		return "grace_ended"
	case now.After(s.Expires):
		return "expired"
	case left <= day:
		return "expires_1d"
	case left <= 7*day:
		return "expires_7d"
	case left <= 14*day:
		return "expires_14d"
	case left <= 30*day:
		return "expires_30d"
	}
	return ""
}

// CheckExpiry records one license.expiry_warning audit event the first time
// the license reaches each stage (see stage). It is idempotent across
// replicas and restarts. It returns the stage that applies now.
func (s *Service) CheckExpiry(ctx context.Context) (string, error) {
	snap := s.License.Snapshot()
	now := s.Now()
	st := stage(snap, now)
	if st == "" {
		return "", nil
	}
	// The key includes the expiry, so that a renewed license starts afresh.
	key := fmt.Sprintf("%s@%d", snap.LicenseID, snap.Expires.Unix())
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO license_notices (license_id, stage, notified_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, key, st, now)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return s.Audit.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "license.expiry_warning",
			Target: audit.Target{Type: "license", ID: snap.LicenseID}, Outcome: audit.Success,
			Details: map[string]any{
				"stage": st, "plan": string(snap.Plan), "status": string(snap.Status),
				"expires": snap.Expires.UTC().Format(time.RFC3339), "grace_ends": snap.GraceEnds.UTC().Format(time.RFC3339),
			},
		})
	})
	if err != nil {
		return st, fmt.Errorf("licenseadmin: record expiry notice: %w", err)
	}
	return st, nil
}

// Run keeps the installation in step with the database and the clock until
// ctx ends: it picks up a key uploaded on another replica every minute and
// checks the expiry stages every 15 minutes.
func (s *Service) Run(ctx context.Context) error {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for n := 0; ; n++ {
		if n%15 == 0 {
			if _, err := s.CheckExpiry(ctx); err != nil && ctx.Err() == nil {
				s.Logger.WarnContext(ctx, "license: expiry check failed", "error", LogText(err))
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		if err := s.Load(ctx); err != nil && ctx.Err() == nil {
			s.Logger.WarnContext(ctx, "license: reload failed", "error", LogText(err))
		}
	}
}
