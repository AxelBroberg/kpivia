// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package privacy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
)

// Errors of the privacy operations; their messages are safe to show.
var (
	// ErrNotFound: no such user.
	ErrNotFound = errors.New("privacy: user not found")
	// ErrSelf: people cannot erase themselves, so that an administrator is
	// never locked out by a slip.
	ErrSelf = errors.New("privacy: you cannot erase your own account")
	// ErrLastAdmin: erasing would leave no active administrator.
	ErrLastAdmin = errors.New("privacy: this is the only active administrator")
	// ErrConfirmation: the confirmation did not match the account's email address.
	ErrConfirmation = errors.New("privacy: the confirmation does not match the account's email address")
)

// maxExportRows bounds each list of an export.
const maxExportRows = 10000

// Service implements the privacy operations.
type Service struct {
	db    *pgxpool.Pool
	audit audit.Recorder
	actor func(context.Context) audit.Actor
	now   func() time.Time
	// Retention lists the effective retention settings shown with the
	// inventory.
	retention []RetentionSetting
	instance  string
	erasers   []Eraser
}

// Option configures a Service.
type Option func(*Service)

// WithRetention sets the retention settings shown next to the inventory.
func WithRetention(r []RetentionSetting) Option { return func(s *Service) { s.retention = r } }

// WithInstanceName names the controller's installation in generated documents.
func WithInstanceName(n string) Option { return func(s *Service) { s.instance = n } }

// WithClock replaces the clock, for tests.
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// New returns a Service.
func New(db *pgxpool.Pool, rec audit.Recorder, actor func(context.Context) audit.Actor, opts ...Option) *Service {
	s := &Service{db: db, audit: rec, actor: actor, now: time.Now, instance: "Kpivia"}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Retention returns the retention settings shown with the inventory.
func (s *Service) Retention() []RetentionSetting {
	return append([]RetentionSetting(nil), s.retention...)
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, action string, target uuid.UUID, details map[string]any) error {
	ev := audit.Event{
		Actor: s.actor(ctx), Action: action, Outcome: audit.Success, Details: details,
		Target: audit.Target{Type: "user", ID: target.String()},
	}
	if tx != nil {
		if rec, ok := s.audit.(audit.TxRecorder); ok {
			return rec.RecordTx(ctx, tx, ev)
		}
	}
	return s.audit.Record(ctx, ev)
}

// ErasureResult counts what an erasure removed.
type ErasureResult struct {
	// AuditEventsPseudonymised is how many audit events lost their personal
	// data (name, IP address, user agent).
	AuditEventsPseudonymised int64
	QueriesDeleted           int64
	RecipientsDeleted        int64
	// Others counts what each Eraser removed, by its name.
	Others map[string]int64
}

// Eraser removes a person's data held by another module, for example input
// tables. It runs before the account is deleted and is given the person's
// user ID; the number it returns is reported in the audit event.
type Eraser struct {
	// Name keys the count in the result and the audit event.
	Name string
	Run  func(ctx context.Context, person uuid.UUID) (int64, error)
}

// WithEraser adds a module's erasure step.
func WithEraser(e Eraser) Option { return func(s *Service) { s.erasers = append(s.erasers, e) } }

// querier is the part of pgx used by checks, satisfied by pools and transactions.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// check refuses erasures that must not happen and returns the account's
// email address and kind.
func (s *Service) check(ctx context.Context, q querier, id uuid.UUID, confirmEmail, lock string) (email, kind string, err error) {
	if s.actor(ctx).ID == id.String() {
		return "", "", ErrSelf
	}
	err = q.QueryRow(ctx, `SELECT email, kind FROM users WHERE id = $1`+lock, id).Scan(&email, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("privacy: read user: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(confirmEmail), email) {
		return "", "", ErrConfirmation
	}
	var holdsAdmin bool
	var otherAdmins int64
	err = q.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM role_assignments ra JOIN roles r ON r.id = ra.role_id
               WHERE r.key = 'admin' AND ra.principal_type = 'user' AND ra.principal_id = $1),
       (SELECT count(*) FROM role_assignments ra JOIN roles r ON r.id = ra.role_id
          JOIN users u ON u.id = ra.principal_id
         WHERE r.key = 'admin' AND ra.principal_type = 'user' AND u.status = 'active'
           AND u.kind = 'user' AND u.id <> $1)`, id).Scan(&holdsAdmin, &otherAdmins)
	if err != nil {
		return "", "", fmt.Errorf("privacy: check administrators: %w", err)
	}
	if holdsAdmin && otherAdmins == 0 {
		return "", "", ErrLastAdmin
	}
	return email, kind, nil
}

// Erase removes a person: the account and everything that depends on it, the
// person's query history, recipient entries with their email address, data
// held by other modules (see Eraser), and the personal data of their audit
// events, which are pseudonymised. The audit chain stays valid. confirmEmail
// must equal the account's email address.
func (s *Service) Erase(ctx context.Context, id uuid.UUID, confirmEmail string) (*ErasureResult, error) {
	// Refuse early, before other modules erase anything.
	if _, _, err := s.check(ctx, s.db, id, confirmEmail, ""); err != nil {
		return nil, err
	}
	res := &ErasureResult{Others: map[string]int64{}}
	for _, e := range s.erasers {
		n, err := e.Run(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("privacy: erase %s: %w", e.Name, err)
		}
		res.Others[e.Name] = n
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	email, kind, err := s.check(ctx, tx, id, confirmEmail, " FOR UPDATE")
	if err != nil {
		return nil, err
	}
	idText := id.String()
	// Recipient rows that name only the address are the person's data too.
	for _, table := range []string{"report_recipients", "alert_recipients", "follow_recipients"} {
		tag, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE lower(email) = lower($1)`, email)
		if err != nil {
			return nil, fmt.Errorf("privacy: delete %s: %w", table, err)
		}
		res.RecipientsDeleted += tag.RowsAffected()
	}
	tag, err := tx.Exec(ctx, `DELETE FROM query_history WHERE principal = $1`, idText)
	if err != nil {
		return nil, fmt.Errorf("privacy: delete query history: %w", err)
	}
	res.QueriesDeleted = tag.RowsAffected()
	// The events stay; deleting their personal row pseudonymises them and the
	// hash chain still verifies (it commits to a salted digest of that row).
	tag, err = tx.Exec(ctx, `
DELETE FROM audit_event_personal p USING audit_events e
WHERE e.seq = p.seq AND e.actor_id = $1`, idText)
	if err != nil {
		return nil, fmt.Errorf("privacy: pseudonymise audit events: %w", err)
	}
	res.AuditEventsPseudonymised = tag.RowsAffected()
	// Sessions, tokens, second factors, memberships, role assignments, grants,
	// attributes, identity links, subscriptions, alerts and follows go with
	// the account (foreign keys cascade).
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
		return nil, fmt.Errorf("privacy: delete user: %w", err)
	}
	details := map[string]any{
		"kind": kind, "auditEventsPseudonymised": res.AuditEventsPseudonymised,
		"queriesDeleted": res.QueriesDeleted, "recipientsDeleted": res.RecipientsDeleted,
	}
	for k, v := range res.Others {
		details[k] = v
	}
	if err := s.record(ctx, tx, "privacy.erase", id, details); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
