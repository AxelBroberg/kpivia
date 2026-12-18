// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package seats meters the seats a license covers: active named users and
// viewers over a 30-day window, computed locally from the user tables.
//
// The meter is advisory. Usage above the licensed seats shows a banner and
// starts a 14-day courtesy window; after it, and only then, activating a NEW
// person (accepting an invite, re-enabling a disabled person, first sign-in
// through single sign-on or SCIM) is refused. People who are already active
// are never locked out, and nothing is sent anywhere: the signed usage
// report is exported by an administrator who decides whether to share it.
package seats

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

const (
	// Window is how far back a person counts as active.
	Window = 30 * 24 * time.Hour
	// Courtesy is how long usage may exceed the licensed seats before new
	// activations are refused.
	Courtesy = 14 * 24 * time.Hour
)

// ErrNoLicense is returned by Report when there is no license key to sign
// the report with.
var ErrNoLicense = errors.New("seats: no license key")

// Usage is the metered usage at one moment.
type Usage struct {
	// Named counts active people who hold a role other than Viewer; Viewers
	// counts the other active people (Viewer only, or no role).
	Named   int
	Viewers int
	// NamedLimit and ViewerLimit are the licensed seats; 0 means the license
	// sets no limit (or there is no license), so that pool is only reported.
	NamedLimit  int
	ViewerLimit int
	// Enforced is true when a limit applies: an active or grace license with
	// at least one limit.
	Enforced bool
	// AtLimit: a pool is full or over. OverLimit: a pool is over.
	AtLimit   bool
	OverLimit bool
	// OverSince is when usage first exceeded the seats (zero when it does
	// not). CourtesyEnds is OverSince plus Courtesy; once past, new
	// activations are refused.
	OverSince    time.Time
	CourtesyEnds time.Time
	// Blocking: new activations are refused now.
	Blocking bool
	Window   time.Duration
	At       time.Time
}

// Service meters seats.
type Service struct {
	db         *pgxpool.Pool
	lic        *license.Manager
	audit      audit.TxRecorder
	now        func() time.Time
	instanceID func(context.Context) string
	logger     *slog.Logger
}

// Deps are the dependencies of Service.
type Deps struct {
	DB      *pgxpool.Pool
	License *license.Manager
	Audit   audit.TxRecorder
	// InstanceID names this installation in usage reports (optional).
	InstanceID func(context.Context) string
	Logger     *slog.Logger
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

// New returns a Service.
func New(d Deps) *Service {
	s := &Service{db: d.DB, lic: d.License, audit: d.Audit, now: d.Now, instanceID: d.InstanceID, logger: d.Logger}
	if s.now == nil {
		s.now = time.Now
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	return s
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// countSQL counts active people: a status of active, and a sign-in or
// session activity (or, for people who never signed in, their creation)
// within the window. A person is a named user when they hold any role other
// than viewer, directly or through a group.
const countSQL = `
SELECT count(*) FILTER (WHERE named), count(*) FILTER (WHERE NOT named)
FROM (
    SELECT EXISTS (
        SELECT 1 FROM role_assignments ra JOIN roles r ON r.id = ra.role_id
        WHERE r.key <> 'viewer' AND (
            (ra.principal_type = 'user' AND ra.principal_id = u.id)
            OR (ra.principal_type = 'group' AND ra.principal_id IN (SELECT gm.group_id FROM group_members gm WHERE gm.user_id = u.id))
        )
    ) AS named
    FROM users u
    WHERE u.kind = 'user' AND u.status = 'active'
      AND GREATEST(u.last_login_at, u.created_at, (SELECT max(s.last_seen_at) FROM sessions s WHERE s.user_id = u.id)) >= $1
) people`

// usage computes the usage with q (the pool or a transaction).
func (s *Service) usage(ctx context.Context, q queryer, state time.Time) (Usage, error) {
	now := s.now()
	u := Usage{Window: Window, At: now}
	if err := q.QueryRow(ctx, countSQL, now.Add(-Window)).Scan(&u.Named, &u.Viewers); err != nil {
		return Usage{}, fmt.Errorf("seats: count: %w", err)
	}
	snap := s.lic.Snapshot()
	if snap.Status == license.StatusActive || snap.Status == license.StatusGrace {
		u.NamedLimit, u.ViewerLimit = snap.Seats, snap.ViewerSeats
	}
	u.Enforced = u.NamedLimit > 0 || u.ViewerLimit > 0
	if u.Enforced {
		namedOver := u.NamedLimit > 0 && u.Named > u.NamedLimit
		viewerOver := u.ViewerLimit > 0 && u.Viewers > u.ViewerLimit
		u.OverLimit = namedOver || viewerOver
		u.AtLimit = u.OverLimit || (u.NamedLimit > 0 && u.Named == u.NamedLimit) || (u.ViewerLimit > 0 && u.Viewers == u.ViewerLimit)
	}
	if u.OverLimit && !state.IsZero() {
		u.OverSince = state
		u.CourtesyEnds = state.Add(Courtesy)
		u.Blocking = now.After(u.CourtesyEnds)
	}
	return u, nil
}

func (s *Service) overSince(ctx context.Context, q queryer) (time.Time, error) {
	var t *time.Time
	if err := q.QueryRow(ctx, `SELECT over_since FROM seat_state WHERE singleton`).Scan(&t); err != nil {
		return time.Time{}, fmt.Errorf("seats: read state: %w", err)
	}
	if t == nil {
		return time.Time{}, nil
	}
	return *t, nil
}

// Usage returns the current usage without changing anything.
func (s *Service) Usage(ctx context.Context) (Usage, error) {
	since, err := s.overSince(ctx, s.db)
	if err != nil {
		return Usage{}, err
	}
	return s.usage(ctx, s.db, since)
}

// Refresh recomputes the usage and keeps the courtesy window and the audit
// trail in step: the first time usage exceeds the seats it starts the window
// and records license.seat_overage; when usage falls back within the seats
// the window is cleared and license.seat_overage.resolved is recorded. It
// also updates the Prometheus gauges. Call it periodically (Run) and when an
// administrator looks at the usage.
func (s *Service) Refresh(ctx context.Context) (Usage, error) {
	since, err := s.overSince(ctx, s.db)
	if err != nil {
		return Usage{}, err
	}
	u, err := s.usage(ctx, s.db, since)
	if err != nil {
		return Usage{}, err
	}
	switch {
	case u.OverLimit && since.IsZero():
		if u, err = s.markOver(ctx, u); err != nil {
			return Usage{}, err
		}
	case !u.OverLimit && !since.IsZero():
		if err := s.clearOver(ctx, u); err != nil {
			return Usage{}, err
		}
	}
	observe(u)
	return u, nil
}

func (s *Service) markOver(ctx context.Context, u Usage) (Usage, error) {
	now := s.now()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE seat_state SET over_since = $1, updated_at = $1 WHERE singleton AND over_since IS NULL`, now)
		if err != nil || tag.RowsAffected() == 0 {
			return err // another replica started the window and recorded it
		}
		return s.audit.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "license.seat_overage",
			Target: audit.Target{Type: "license", ID: s.lic.Snapshot().LicenseID}, Outcome: audit.Success,
			Details: map[string]any{
				"named": u.Named, "named_limit": u.NamedLimit, "viewers": u.Viewers, "viewer_limit": u.ViewerLimit,
				"courtesy_ends": now.Add(Courtesy).UTC().Format(time.RFC3339),
			},
		})
	})
	if err != nil {
		return Usage{}, fmt.Errorf("seats: start courtesy window: %w", err)
	}
	return s.Usage(ctx)
}

func (s *Service) clearOver(ctx context.Context, u Usage) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE seat_state SET over_since = NULL, updated_at = now() WHERE singleton AND over_since IS NOT NULL`)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return s.audit.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "license.seat_overage.resolved",
			Target: audit.Target{Type: "license", ID: s.lic.Snapshot().LicenseID}, Outcome: audit.Success,
			Details: map[string]any{"named": u.Named, "viewers": u.Viewers},
		})
	})
	if err != nil {
		return fmt.Errorf("seats: clear courtesy window: %w", err)
	}
	return nil
}

// Guard is an auth.ActivationGuard: it refuses to activate a new person
// when usage is over the seats and the courtesy window has passed. Within
// the window, or within the seats, activation goes ahead (and the next
// Refresh starts the window). A database error does not block: seat metering
// must never lock people out.
func (s *Service) Guard(ctx context.Context, tx pgx.Tx) error {
	since, err := s.overSince(ctx, tx)
	if err != nil {
		s.logger.WarnContext(ctx, "seats: guard skipped", "error", err)
		return nil
	}
	u, err := s.usage(ctx, tx, since)
	if err != nil {
		s.logger.WarnContext(ctx, "seats: guard skipped", "error", err)
		return nil
	}
	if !u.Blocking {
		return nil
	}
	if rerr := s.recordDenied(ctx, u); rerr != nil {
		s.logger.WarnContext(ctx, "seats: recording refused activation failed", "error", rerr)
	}
	return fmt.Errorf("%w: %d of %d seats used since %s", auth.ErrSeatLimit, u.Named, u.NamedLimit, u.OverSince.Format(time.DateOnly))
}

// recordDenied audits a refused activation outside the activation's
// transaction, which is about to roll back.
func (s *Service) recordDenied(ctx context.Context, u Usage) error {
	return pgx.BeginFunc(context.WithoutCancel(ctx), s.db, func(tx pgx.Tx) error {
		return s.audit.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "license.activation_refused",
			Target: audit.Target{Type: "license", ID: s.lic.Snapshot().LicenseID}, Outcome: audit.Denied,
			Details: map[string]any{"named": u.Named, "named_limit": u.NamedLimit, "viewers": u.Viewers, "viewer_limit": u.ViewerLimit},
		})
	})
}

// RefreshInterval is how often Run recomputes the usage.
const RefreshInterval = 15 * time.Minute

// Run refreshes the usage until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		if _, err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
			s.logger.WarnContext(ctx, "seats: refresh failed", "error", err)
		}
		t.Reset(RefreshInterval)
	}
}

// Report is the content of a usage report.
type Report struct {
	Version     int        `json:"version"`
	GeneratedAt time.Time  `json:"generatedAt"`
	InstanceID  string     `json:"instanceId,omitempty"`
	LicenseID   string     `json:"licenseId"`
	Company     string     `json:"company"`
	Plan        string     `json:"plan"`
	WindowDays  int        `json:"windowDays"`
	Named       int        `json:"namedUsers"`
	Viewers     int        `json:"viewerUsers"`
	NamedLimit  int        `json:"namedSeats"`
	ViewerLimit int        `json:"viewerSeats"`
	OverSince   *time.Time `json:"overSince,omitempty"`
}

// SignedReport is the file an administrator exports. Payload is the JSON of
// a Report, base64url encoded; Signature authenticates it (license.SignReport).
type SignedReport struct {
	Payload   string `json:"payload"`
	Algorithm string `json:"alg"`
	Signature string `json:"signature"`
}

// Report builds the signed usage report. It contains counts only: no names,
// emails or other personal data. It returns ErrNoLicense without a key.
func (s *Service) Report(ctx context.Context) (SignedReport, error) {
	snap := s.lic.Snapshot()
	if snap.LicenseID == "" {
		return SignedReport{}, ErrNoLicense
	}
	u, err := s.Usage(ctx)
	if err != nil {
		return SignedReport{}, err
	}
	r := Report{
		Version: 1, GeneratedAt: s.now().UTC().Truncate(time.Second), LicenseID: snap.LicenseID, Company: snap.Company,
		Plan: string(snap.Plan), WindowDays: int(Window / (24 * time.Hour)),
		Named: u.Named, Viewers: u.Viewers, NamedLimit: snap.Seats, ViewerLimit: snap.ViewerSeats,
	}
	if s.instanceID != nil {
		r.InstanceID = s.instanceID(ctx)
	}
	if !u.OverSince.IsZero() {
		t := u.OverSince.UTC()
		r.OverSince = &t
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return SignedReport{}, err
	}
	sig, ok := s.lic.SignReport(raw)
	if !ok {
		return SignedReport{}, ErrNoLicense
	}
	return SignedReport{Payload: base64.RawURLEncoding.EncodeToString(raw), Algorithm: license.ReportAlgorithm, Signature: sig}, nil
}
