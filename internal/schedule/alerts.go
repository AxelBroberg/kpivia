// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
)

// MaxSnooze bounds how long an alert can be snoozed.
const MaxSnooze = 30 * 24 * time.Hour

// AlertInput creates or replaces the settings of an alert.
type AlertInput struct {
	Name             string
	TargetKind       string // question (default) or document
	TargetID         uuid.UUID
	TargetBlock      string // the table or chart of a document
	Condition        json.RawMessage
	Cron             string
	Rule             *Rule // instead of Cron
	Timezone         string
	RepeatMinutes    int
	NotifyOnRecovery bool
	SendAsOwner      bool
	Enabled          bool
	Recipients       []RecipientInput
}

// Alert is a stored alert.
type Alert struct {
	ID               uuid.UUID
	OwnerID          uuid.UUID
	Name             string
	TargetKind       string
	TargetID         uuid.UUID
	TargetBlock      string
	Condition        json.RawMessage
	Cron             string
	Rule             *Rule // instead of Cron
	Timezone         string
	RepeatMinutes    int
	NotifyOnRecovery bool
	SendAsOwner      bool
	Enabled          bool
	SnoozedUntil     *time.Time
	NextRunAt        *time.Time
	LastRunAt        *time.Time
	Recipients       []Recipient
	// State is the caller's own state ("" before the first evaluation, or
	// when the caller is not a recipient). Other recipients' states are not
	// shown: they may be based on data the caller cannot see.
	State     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func toAlert(r queries.Alert) Alert {
	return Alert{
		ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, TargetKind: r.TargetKind, TargetID: r.TargetID, TargetBlock: deref(r.TargetBlock),
		Condition: r.Condition, Cron: r.Cron, Rule: parseRule(r.Rule), Timezone: r.Timezone, RepeatMinutes: int(r.RepeatMinutes),
		NotifyOnRecovery: r.NotifyOnRecovery, SendAsOwner: r.SendAsOwner, Enabled: r.Enabled,
		SnoozedUntil: ptrTime(r.SnoozedUntil), NextRunAt: ptrTime(r.NextRunAt), LastRunAt: ptrTime(r.LastRunAt),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (s *Service) validateAlert(ctx context.Context, in *AlertInput, prevSendAsOwner bool) (*time.Time, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > MaxNameLen {
		return nil, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalid, MaxNameLen)
	}
	if _, err := ParseCondition(in.Condition); err != nil {
		return nil, err
	}
	if in.RepeatMinutes < 0 || in.RepeatMinutes > 10080 {
		return nil, fmt.Errorf("%w: repeat must be between 0 and 10080 minutes", ErrInvalid)
	}
	if in.SendAsOwner && !prevSendAsOwner {
		if !s.deps.AllowSendAsOwner {
			return nil, fmt.Errorf("%w: send as owner is disabled on this server", ErrInvalid)
		}
		if err := s.deps.Checker.Require(ctx, authz.SchedulesAdmin); err != nil {
			return nil, err
		}
	}
	if len(in.Recipients) == 0 || len(in.Recipients) > MaxRecipients {
		return nil, fmt.Errorf("%w: between 1 and %d recipients are required", ErrInvalid, MaxRecipients)
	}
	if err := s.validateAlertTarget(ctx, in); err != nil {
		return nil, err
	}
	for i := range in.Recipients {
		if err := s.validateRecipient(ctx, &in.Recipients[i]); err != nil {
			return nil, err
		}
	}
	next, err := prepareSchedule(in.Cron, in.Rule, in.Timezone, s.deps.Now())
	if err != nil {
		return nil, err
	}
	if !in.Enabled {
		return nil, nil
	}
	return &next, nil
}

func (s *Service) validateAlertTarget(ctx context.Context, in *AlertInput) error {
	if in.TargetKind == "" {
		in.TargetKind = TargetQuestion
	}
	kind := content.KindQuestion
	switch in.TargetKind {
	case TargetQuestion:
		in.TargetBlock = ""
	case TargetDocument:
		kind = content.KindDocument
		if s.deps.Reports == nil {
			return fmt.Errorf("%w: documents cannot be watched on this server", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: target kind must be question or document", ErrInvalid)
	}
	item, err := s.deps.Content.GetItem(ctx, kind, in.TargetID)
	if errors.Is(err, content.ErrNotFound) {
		return fmt.Errorf("%w: %s not found", ErrInvalid, in.TargetKind)
	}
	if err != nil {
		return err
	}
	if in.TargetKind == TargetDocument {
		if _, _, _, err := content.BlockQuery(item.Definition, in.TargetBlock); err != nil {
			return fmt.Errorf("%w: the document has no such table or chart", ErrInvalid)
		}
	}
	return nil
}

func (s *Service) writeAlertRecipients(ctx context.Context, q *queries.Queries, id uuid.UUID, rs []RecipientInput) error {
	if err := q.DeleteAlertRecipients(ctx, id); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, r := range rs {
		key := string(r.Kind) + "|" + r.Email
		if r.UserID != nil {
			key += r.UserID.String()
		}
		if r.ChannelID != nil {
			key += r.ChannelID.String()
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		var email *string
		if r.Kind == RecipientEmail {
			email = &r.Email
		}
		if err := q.InsertAlertRecipient(ctx, queries.InsertAlertRecipientParams{
			ID: uuid.Must(uuid.NewV7()), AlertID: id, Kind: string(r.Kind), UserID: r.UserID, Email: email, ChannelID: r.ChannelID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) alertRecipients(ctx context.Context, id uuid.UUID) ([]Recipient, error) {
	rows, err := s.q.ListAlertRecipients(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Recipient, len(rows))
	for i, r := range rows {
		rc := Recipient{ID: r.ID, Kind: RecipientKind(r.Kind), UserID: r.UserID, ChannelID: r.ChannelID}
		switch rc.Kind {
		case RecipientUser:
			if r.UserName != nil {
				rc.Label = *r.UserName
			}
		case RecipientEmail:
			if r.Email != nil {
				rc.Email, rc.Label = *r.Email, *r.Email
			}
		case RecipientChannel:
			if r.ChannelName != nil {
				rc.Label = *r.ChannelName
			}
		}
		out[i] = rc
	}
	return out, nil
}

// CreateAlert stores an alert owned by the caller.
func (s *Service) CreateAlert(ctx context.Context, in AlertInput) (Alert, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return Alert{}, err
	}
	if err := s.deps.Checker.Require(ctx, authz.SchedulesManage); err != nil {
		return Alert{}, err
	}
	next, err := s.validateAlert(ctx, &in, false)
	if err != nil {
		return Alert{}, err
	}
	id := uuid.Must(uuid.NewV7())
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.InsertAlert(ctx, queries.InsertAlertParams{
			ID: id, OwnerID: sub.UserID, Name: in.Name, TargetKind: in.TargetKind, TargetID: in.TargetID, Condition: in.Condition,
			Cron: in.Cron, Timezone: in.Timezone, RepeatMinutes: int32(in.RepeatMinutes), NotifyOnRecovery: in.NotifyOnRecovery, //nolint:gosec // validated to 0..10080
			SendAsOwner: in.SendAsOwner, Enabled: in.Enabled, NextRunAt: tsOf(next), Rule: storedRule(in.Rule), TargetBlock: ptrString(in.TargetBlock),
		}); err != nil {
			return err
		}
		if err := s.writeAlertRecipients(ctx, q, id, in.Recipients); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "alert.create", "alert", id, map[string]any{
			"target": in.TargetID.String(), "recipients": len(in.Recipients), "send_as_owner": in.SendAsOwner,
		})
	})
	if err != nil {
		return Alert{}, err
	}
	return s.GetAlert(ctx, id)
}

func (s *Service) loadAlert(ctx context.Context, id uuid.UUID) (queries.Alert, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return queries.Alert{}, err
	}
	row, err := s.q.GetAlert(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, err
	}
	if row.OwnerID != sub.UserID && !s.isAdmin(ctx) {
		return queries.Alert{}, ErrNotFound
	}
	return row, nil
}

func (s *Service) fillAlert(ctx context.Context, a *Alert) error {
	var err error
	if a.Recipients, err = s.alertRecipients(ctx, a.ID); err != nil {
		return err
	}
	// The caller's own state only.
	for _, r := range a.Recipients {
		if r.UserID != nil && s.deps.Subject != nil {
			if sub, ok := s.deps.Subject(ctx); ok && sub.UserID == *r.UserID {
				st, err := s.q.GetAlertState(ctx, queries.GetAlertStateParams{AlertID: a.ID, RecipientID: r.ID})
				if err == nil {
					a.State = st.State
				}
			}
		}
	}
	return nil
}

// GetAlert returns one alert (owner or schedules.admin).
func (s *Service) GetAlert(ctx context.Context, id uuid.UUID) (Alert, error) {
	row, err := s.loadAlert(ctx, id)
	if err != nil {
		return Alert{}, err
	}
	a := toAlert(row)
	return a, s.fillAlert(ctx, &a)
}

// ListAlerts returns the caller's alerts, or everyone's with all and
// schedules.admin.
func (s *Service) ListAlerts(ctx context.Context, all bool) ([]Alert, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return nil, err
	}
	var owner *uuid.UUID
	if !all || !s.isAdmin(ctx) {
		owner = &sub.UserID
	}
	rows, err := s.q.ListAlerts(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]Alert, len(rows))
	for i, r := range rows {
		out[i] = toAlert(r)
		if err := s.fillAlert(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// UpdateAlert replaces an alert's settings; the target cannot change.
func (s *Service) UpdateAlert(ctx context.Context, id uuid.UUID, in AlertInput) (Alert, error) {
	cur, err := s.loadAlert(ctx, id)
	if err != nil {
		return Alert{}, err
	}
	in.TargetKind, in.TargetID, in.TargetBlock = cur.TargetKind, cur.TargetID, deref(cur.TargetBlock)
	next, err := s.validateAlert(ctx, &in, cur.SendAsOwner)
	if err != nil {
		return Alert{}, err
	}
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.UpdateAlert(ctx, queries.UpdateAlertParams{
			ID: id, Name: in.Name, Condition: in.Condition, Cron: in.Cron, Timezone: in.Timezone,
			RepeatMinutes: int32(in.RepeatMinutes), NotifyOnRecovery: in.NotifyOnRecovery, SendAsOwner: in.SendAsOwner, //nolint:gosec // validated to 0..10080
			Enabled: in.Enabled, NextRunAt: tsOf(next), Rule: storedRule(in.Rule),
		}); err != nil {
			return err
		}
		if err := s.writeAlertRecipients(ctx, q, id, in.Recipients); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "alert.update", "alert", id, map[string]any{
			"recipients": len(in.Recipients), "send_as_owner": in.SendAsOwner, "enabled": in.Enabled,
		})
	})
	if err != nil {
		return Alert{}, err
	}
	return s.GetAlert(ctx, id)
}

// DeleteAlert removes an alert and its history.
func (s *Service) DeleteAlert(ctx context.Context, id uuid.UUID) error {
	if _, err := s.loadAlert(ctx, id); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		if _, err := s.q.WithTx(tx).DeleteAlert(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "alert.delete", "alert", id, nil)
	})
}

// Snooze suppresses notices until the given time; a nil until clears it.
// Evaluation continues, so history stays complete, and a state that still
// holds when the snooze ends is announced then.
func (s *Service) Snooze(ctx context.Context, id uuid.UUID, until *time.Time) (Alert, error) {
	if _, err := s.loadAlert(ctx, id); err != nil {
		return Alert{}, err
	}
	if until != nil {
		now := s.deps.Now()
		if !until.After(now) || until.After(now.Add(MaxSnooze)) {
			return Alert{}, fmt.Errorf("%w: snooze must end within the next %d days", ErrInvalid, int(MaxSnooze.Hours()/24))
		}
	}
	err := pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		if _, err := s.q.WithTx(tx).SnoozeAlert(ctx, queries.SnoozeAlertParams{ID: id, SnoozedUntil: tsOf(until)}); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "alert.snooze", "alert", id, map[string]any{"cleared": until == nil})
	})
	if err != nil {
		return Alert{}, err
	}
	return s.GetAlert(ctx, id)
}

// AlertEvent is a state change or notice. State names are only filled for
// the caller's own events; other recipients' states may reflect data the
// caller cannot see.
type AlertEvent struct {
	ID        uuid.UUID
	Recipient string // label
	Own       bool
	From, To  string
	Notice    string
	At        time.Time
}

// AlertHistory lists recent events.
func (s *Service) AlertHistory(ctx context.Context, id uuid.UUID) ([]AlertEvent, error) {
	if _, err := s.loadAlert(ctx, id); err != nil {
		return nil, err
	}
	me, _ := s.deps.Subject(ctx)
	rs, err := s.alertRecipients(ctx, id)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]Recipient{}
	for _, r := range rs {
		byID[r.ID] = r
	}
	rows, err := s.q.ListAlertEvents(ctx, queries.ListAlertEventsParams{AlertID: id, Limit: 100})
	if err != nil {
		return nil, err
	}
	out := make([]AlertEvent, 0, len(rows))
	for _, e := range rows {
		r := byID[e.RecipientID]
		ev := AlertEvent{ID: e.ID, Recipient: r.Label, Notice: e.Notice, At: e.CreatedAt}
		if r.UserID != nil && *r.UserID == me.UserID {
			ev.Own, ev.From, ev.To = true, e.FromState, e.ToState
		} else if e.Notice == "none" || e.Notice == "suppressed" {
			continue // would reveal a state the caller may not be able to see
		}
		out = append(out, ev)
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func ptrString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
