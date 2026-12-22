// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
)

// AlertTickArgs is the periodic job that enqueues due alert evaluations.
type AlertTickArgs struct{}

// Kind implements river.JobArgs.
func (AlertTickArgs) Kind() string { return "alert.tick" }

// AlertArgs evaluates one alert. It carries an ID only.
type AlertArgs struct {
	AlertID uuid.UUID `json:"alert_id"`
}

// Kind implements river.JobArgs.
func (AlertArgs) Kind() string { return "alert.evaluate" }

// InsertOpts collapses duplicate pending evaluations of an alert.
func (AlertArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// RegisterAlerts adds the alert workers and periodic tick to reg.
func RegisterAlerts(reg *jobs.Registry, s *Service) {
	jobs.Register(reg, &alertTickWorker{svc: s})
	jobs.Register(reg, &alertWorker{svc: s})
	reg.Periodic(TickInterval, func() river.JobArgs { return AlertTickArgs{} }, true)
}

type alertTickWorker struct {
	river.WorkerDefaults[AlertTickArgs]
	svc *Service
}

func (w *alertTickWorker) Work(ctx context.Context, _ *river.Job[AlertTickArgs]) error {
	_, err := w.svc.TickAlerts(ctx)
	return err
}

type alertWorker struct {
	river.WorkerDefaults[AlertArgs]
	svc *Service
}

func (w *alertWorker) Timeout(*river.Job[AlertArgs]) time.Duration { return 10 * time.Minute }

func (w *alertWorker) Work(ctx context.Context, j *river.Job[AlertArgs]) error {
	return w.svc.EvaluateAlert(ctx, j.Args.AlertID)
}

// TickAlerts enqueues an evaluation for every due alert and advances its
// schedule.
func (s *Service) TickAlerts(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		now := s.deps.Now()
		due, err := q.ClaimDueAlerts(ctx, queries.ClaimDueAlertsParams{Now: now, MaxRows: tickBatch})
		if err != nil || len(due) == 0 {
			return err
		}
		enq := s.jobs
		if enq == nil {
			rc, err := river.ClientFromContextSafely[pgx.Tx](ctx)
			if err != nil {
				return err
			}
			enq = riverEnqueuer{rc}
		}
		for _, d := range due {
			np, due, nerr := advance(d.Cron, d.Rule, d.Timezone, now)
			if nerr != nil {
				logging.FromContext(ctx).WarnContext(ctx, "alert schedule is invalid; it will not run again", "alert", d.ID.String())
			}
			if err := q.AdvanceAlert(ctx, queries.AdvanceAlertParams{ID: d.ID, NextRunAt: tsOf(np), LastRunAt: now}); err != nil {
				return err
			}
			if !due {
				continue
			}
			if _, err := enq.InsertTx(ctx, tx, AlertArgs{AlertID: d.ID}, nil); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// EvaluateNow queues an immediate evaluation.
func (s *Service) EvaluateNow(ctx context.Context, id uuid.UUID) error {
	if _, err := s.loadAlert(ctx, id); err != nil {
		return err
	}
	if s.jobs == nil {
		return errors.New("schedule: job queue unavailable")
	}
	if _, err := s.jobs.Insert(ctx, AlertArgs{AlertID: id}, nil); err != nil {
		return err
	}
	return s.record(ctx, nil, s.actor(ctx), "alert.evaluate", "alert", id, map[string]any{"trigger": "manual"})
}

// notice is what to do after an evaluation.
type notice struct {
	Send       bool // deliver a message
	Suppressed bool // would send, but the alert is snoozed
	SetSilent  bool // update notified_state without a message
}

// decideNotice implements de-duplication: a message goes out when the state
// differs from what the recipient was last told, and again while firing only
// when repeat has elapsed. Recovery is announced when notifyRecovery is set.
func decideNotice(state, notified string, notifiedAt *time.Time, now time.Time, snoozed bool, repeatMinutes int, notifyRecovery bool) notice {
	switch {
	case state == StateOK && notified == StateOK:
		return notice{}
	case state == StateOK: // recovery
		if !notifyRecovery {
			return notice{SetSilent: true}
		}
	case state != notified:
	case state == StateFiring && repeatMinutes > 0 && notifiedAt != nil &&
		now.Sub(*notifiedAt) >= time.Duration(repeatMinutes)*time.Minute:
	default:
		return notice{}
	}
	if snoozed {
		return notice{Suppressed: true}
	}
	return notice{Send: true}
}

// EvaluateAlert evaluates the alert once for every recipient, as that
// recipient, and notifies those whose state changed.
func (s *Service) EvaluateAlert(ctx context.Context, id uuid.UUID) error {
	a, err := s.q.GetAlert(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	cond, err := ParseCondition(a.Condition)
	if err != nil {
		return nil // cannot become valid by retrying
	}
	recips, err := s.q.ListAlertRecipients(ctx, id)
	if err != nil {
		return err
	}
	owner, ownerErr := s.deps.Directory.User(ctx, a.OwnerID)
	retry := 0
	for _, r := range recips {
		if s.evaluateRecipient(ctx, a, cond, r, owner, ownerErr) {
			retry++
		}
	}
	if retry > 0 {
		return fmt.Errorf("%w (%d)", errRetry, retry)
	}
	return nil
}

// evaluateRecipient returns true when it should be retried.
func (s *Service) evaluateRecipient(ctx context.Context, a queries.Alert, cond Condition, r queries.ListAlertRecipientsRow, owner UserRef, ownerErr error) bool {
	now := s.deps.Now()
	subject, target, st, _ := s.resolve(ctx, a.SendAsOwner, owner, ownerErr,
		recipientRef{ID: r.ID, Kind: r.Kind, UserID: r.UserID, Email: r.Email, ChannelID: r.ChannelID})
	if st == "failed" {
		return true
	}
	// An alert condition is data, so a recipient without an account or
	// owner mode gets nothing, not even a notice.
	if st != "" || subject == nil {
		return false
	}
	sctx := s.deps.Directory.As(ctx, *subject)
	tbl, status, _ := s.evaluateAlertTarget(sctx, a)
	if status == "skipped" {
		return false
	}
	if status == "failed" {
		return true
	}
	prev, err := s.q.GetAlertState(ctx, queries.GetAlertStateParams{AlertID: a.ID, RecipientID: r.ID})
	hadState := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	var prevVal *float64
	cur := queries.AlertState{AlertID: a.ID, RecipientID: r.ID, State: StateOK, NotifiedState: StateOK, Since: now}
	if hadState {
		cur, prevVal = prev, prev.LastValue
	}
	out, err := cond.Evaluate(tbl, prevVal)
	if err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "alert condition cannot be evaluated", "alert", a.ID.String())
		return false
	}
	from := cur.State
	next := cur
	next.State, next.LastValue, next.EvaluatedAt = out.State, out.Value, now
	if from != out.State || !hadState {
		next.Since = now
	}
	var notifiedAt *time.Time
	if cur.NotifiedAt.Valid {
		t := cur.NotifiedAt.Time
		notifiedAt = &t
	}
	snoozed := a.SnoozedUntil.Valid && a.SnoozedUntil.Time.After(now)
	n := decideNotice(out.State, cur.NotifiedState, notifiedAt, now, snoozed, int(a.RepeatMinutes), a.NotifyOnRecovery)
	result := "none"
	failed := false
	switch {
	case n.Send:
		msg := alertMessage(s.msgsForRecipient(ctx, r.UserID, r.Email), a, cond, out, from, s.linkFor(a.TargetKind, a.TargetID))
		msg.ID = a.ID.String() + ":" + r.ID.String() + ":" + strconv.FormatInt(now.Unix(), 10)
		if err := s.deps.Delivery.Deliver(ctx, target, msg); err != nil {
			result, failed = "failed", true
			logging.FromContext(ctx).WarnContext(ctx, "alert notice failed", "alert", a.ID.String(), "kind", r.Kind)
			var perm *delivery.PermanentError
			if errors.Is(err, delivery.ErrUnavailable) || errors.As(err, &perm) {
				failed = false // retrying cannot help
			}
		} else {
			result = "sent"
			next.NotifiedState = out.State
			next.NotifiedAt = tsOf(&now)
		}
		_ = s.deps.Audit.Record(ctx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "alert.notify",
			Target:  audit.Target{Type: "alert", ID: a.ID.String()},
			Outcome: map[bool]audit.Outcome{true: audit.Failure, false: audit.Success}[result == "failed"],
			Details: map[string]any{"recipient": r.ID.String(), "kind": r.Kind, "state": out.State},
		})
	case n.Suppressed:
		result = "suppressed"
	case n.SetSilent:
		next.NotifiedState = out.State
	}
	if err := s.q.UpsertAlertState(ctx, queries.UpsertAlertStateParams{
		AlertID: a.ID, RecipientID: r.ID, State: next.State, Since: next.Since, LastValue: next.LastValue,
		EvaluatedAt: next.EvaluatedAt, NotifiedState: next.NotifiedState, NotifiedAt: next.NotifiedAt,
	}); err != nil {
		return true
	}
	if from != out.State || result == "sent" || result == "failed" {
		_ = s.q.InsertAlertEvent(ctx, queries.InsertAlertEventParams{
			ID: uuid.Must(uuid.NewV7()), AlertID: a.ID, RecipientID: r.ID, FromState: from, ToState: out.State, Notice: result,
		})
	}
	return failed
}

func alertMessage(l msgs, a queries.Alert, c Condition, o Outcome, from, link string) delivery.Message {
	m := delivery.Message{Event: "alert." + o.State, Link: link}
	switch o.State {
	case StateFiring:
		m.Subject = fmt.Sprintf(l.alertFiring, a.Name)
		m.Text = fmt.Sprintf(l.alertFiringText, a.Name, describe(l, c, o))
	case StateNoData:
		m.Subject = fmt.Sprintf(l.alertNoData, a.Name)
		m.Text = fmt.Sprintf(l.alertNoDataText, a.Name)
	default:
		m.Subject = fmt.Sprintf(l.alertOK, a.Name)
		m.Text = fmt.Sprintf(l.alertOKText, a.Name, from)
		if o.Value != nil {
			m.Text += fmt.Sprintf(l.alertValue, strconv.FormatFloat(*o.Value, 'f', -1, 64))
		}
	}
	return m
}

var ops = map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<=", "eq": "=", "neq": "!="}

func describe(l msgs, c Condition, o Outcome) string {
	v := ""
	if o.Value != nil {
		v = strconv.FormatFloat(*o.Value, 'f', -1, 64)
	}
	switch c.Kind {
	case CondAnomaly:
		detail := o.Detail
		if o.Verdict != nil {
			detail = l.explainVerdict(*o.Verdict)
		}
		return fmt.Sprintf(l.cond.unusual, c.Column, strings.TrimSuffix(detail, "."))
	case CondThreshold:
		return fmt.Sprintf(l.cond.threshold, l.aggregate(c.Aggregate), c.Column, v, ops[c.Op], strconv.FormatFloat(*c.Value, 'f', -1, 64))
	case CondChange:
		return fmt.Sprintf(l.cond.change, l.aggregate(c.Aggregate), c.Column, v, l.direction(c.Direction), strconv.FormatFloat(*c.Percent, 'f', -1, 64))
	}
	return l.cond.conditionMet
}

func (s *Service) evaluateAlertTarget(ctx context.Context, a queries.Alert) (*Table, string, string) {
	if a.TargetKind != TargetDocument {
		return s.evaluate(ctx, a.TargetID, false)
	}
	if s.deps.Reports == nil {
		return nil, "skipped", reasonUnsupported
	}
	if err := s.deps.Checker.Require(ctx, authz.ContentRead); err != nil {
		return nil, "skipped", reasonNoAccess
	}
	item, err := s.deps.Content.GetItem(ctx, content.KindDocument, a.TargetID)
	if err != nil {
		return nil, "skipped", reasonNoAccess
	}
	tbl, err := s.deps.Reports.DocumentTable(ctx, item, deref(a.TargetBlock))
	switch {
	case errors.Is(err, authz.ErrDenied):
		return nil, "skipped", reasonNoAccess
	case errors.Is(err, ErrUnsupported):
		return nil, "skipped", reasonUnsupported
	case err != nil:
		return nil, "failed", reasonQueryFailed
	}
	return tbl, "", ""
}
