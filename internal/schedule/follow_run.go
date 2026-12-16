// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/insight"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// FollowTickArgs is the periodic job that enqueues due digests.
type FollowTickArgs struct{}

// Kind implements river.JobArgs.
func (FollowTickArgs) Kind() string { return "follow.tick" }

// FollowArgs sends one scheduled digest of a follow. It carries IDs and the
// scheduled time only; the time keeps a retried job on the same period.
type FollowArgs struct {
	FollowID     uuid.UUID `json:"follow_id"`
	ScheduledFor time.Time `json:"scheduled_for"`
}

// Kind implements river.JobArgs.
func (FollowArgs) Kind() string { return "follow.send" }

// InsertOpts allows a few attempts; deliveries already made are not repeated.
func (FollowArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 4} }

// RegisterFollows adds the digest workers and periodic tick to reg.
func RegisterFollows(reg *jobs.Registry, s *Service) {
	jobs.Register(reg, &followTickWorker{svc: s})
	jobs.Register(reg, &followWorker{svc: s})
	reg.Periodic(TickInterval, func() river.JobArgs { return FollowTickArgs{} }, true)
}

type followTickWorker struct {
	river.WorkerDefaults[FollowTickArgs]
	svc *Service
}

func (w *followTickWorker) Work(ctx context.Context, _ *river.Job[FollowTickArgs]) error {
	_, err := w.svc.TickFollows(ctx)
	return err
}

type followWorker struct {
	river.WorkerDefaults[FollowArgs]
	svc *Service
}

func (w *followWorker) Timeout(*river.Job[FollowArgs]) time.Duration { return 15 * time.Minute }

func (w *followWorker) Work(ctx context.Context, j *river.Job[FollowArgs]) error {
	return w.svc.ExecuteFollow(ctx, j.Args.FollowID, j.Args.ScheduledFor)
}

// TickFollows claims due follows, schedules their next run and enqueues one
// send job each.
func (s *Service) TickFollows(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		now := s.deps.Now()
		due, err := q.ClaimDueFollows(ctx, queries.ClaimDueFollowsParams{Now: now, MaxRows: tickBatch})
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
			next, nerr := Next(followCron(insight.Frequency(d.Frequency), int(d.Hour)), d.Timezone, now)
			var np *time.Time
			if nerr == nil {
				np = &next
			} else {
				logging.FromContext(ctx).WarnContext(ctx, "follow schedule is invalid; it will not run again", "follow", d.ID.String())
			}
			if err := q.AdvanceFollow(ctx, queries.AdvanceFollowParams{ID: d.ID, NextRunAt: tsOf(np), LastRunAt: now}); err != nil {
				return err
			}
			if nerr != nil {
				continue
			}
			at := now
			if d.NextRunAt.Valid {
				at = d.NextRunAt.Time
			}
			if _, err := enq.InsertTx(ctx, tx, FollowArgs{FollowID: d.ID, ScheduledFor: at.UTC()}, nil); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// Reasons recorded in addition to the report ones.
const (
	reasonUnsubscribed = "unsubscribed"
	reasonNotDue       = "not_due"
)

// periodKey identifies the week or month a time falls in, in loc.
func periodKey(f insight.Frequency, t time.Time, loc *time.Location) string {
	t = t.In(loc)
	switch f {
	case insight.Weekly:
		y, w := t.ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	case insight.Monthly:
		return t.Format("2006-01")
	}
	return t.Format(time.DateOnly)
}

// stepBack goes one run of a follow of frequency f back from t.
func stepBack(f insight.Frequency, t time.Time) time.Time {
	switch f {
	case insight.Weekly:
		return t.AddDate(0, 0, -7)
	case insight.Monthly:
		return t.AddDate(0, -1, 0)
	}
	return t.AddDate(0, 0, -1)
}

// dueFor tells whether a recipient who chose frequency own gets the run
// scheduled at t of a follow sent at frequency follow: they do when the run
// is the first one in a new week or month of their own frequency.
func dueFor(own, follow insight.Frequency, t time.Time, loc *time.Location) bool {
	if own == "" || own == follow {
		return true
	}
	return periodKey(own, t, loc) != periodKey(own, stepBack(follow, t), loc)
}

func (s *Service) preferencesURL(token string) string {
	return strings.TrimRight(s.deps.PublicURL, "/") + "/digests/preferences#token=" + url.QueryEscape(token)
}

// ExecuteFollow sends the digest scheduled for scheduledFor to every
// recipient, each built as that recipient. Recipients already served in an
// earlier attempt are skipped.
func (s *Service) ExecuteFollow(ctx context.Context, id uuid.UUID, scheduledFor time.Time) error {
	f, err := s.q.GetFollow(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	recips, err := s.q.ListFollowRecipients(ctx, id)
	if err != nil {
		return err
	}
	prior, err := s.q.ListFollowDeliveries(ctx, queries.ListFollowDeliveriesParams{FollowID: id, ScheduledFor: scheduledFor})
	if err != nil {
		return err
	}
	done := map[uuid.UUID]bool{}
	for _, d := range prior {
		done[d.RecipientID] = d.Status == "sent" || d.Status == "skipped"
	}
	loc, err := time.LoadLocation(f.Timezone)
	if err != nil {
		return nil // cannot become valid by retrying
	}
	owner, ownerErr := s.deps.Directory.User(ctx, f.OwnerID)
	retry := 0
	for _, r := range recips {
		if done[r.ID] {
			continue
		}
		status, reason := s.deliverFollow(ctx, f, r, owner, ownerErr, scheduledFor, loc)
		if err := s.q.UpsertFollowDelivery(ctx, queries.UpsertFollowDeliveryParams{
			FollowID: id, RecipientID: r.ID, ScheduledFor: scheduledFor, Status: status, Reason: reason,
		}); err != nil {
			return err
		}
		_ = s.deps.Audit.Record(ctx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "follow.send",
			Target:  audit.Target{Type: "metric_follow", ID: id.String()},
			Outcome: map[bool]audit.Outcome{true: audit.Success, false: audit.Failure}[status != "failed"],
			Details: map[string]any{"recipient": r.ID.String(), "kind": r.Kind, "status": status, "reason": reason},
		})
		if status == "failed" && (reason == reasonDeliver || reason == reasonQueryFailed) {
			retry++
		}
	}
	if retry > 0 {
		return fmt.Errorf("%w (%d)", errRetry, retry)
	}
	return nil
}

func followSpec(f queries.MetricFollow) FollowSpec { return toFollow(f).FollowSpec }

func (s *Service) deliverFollow(ctx context.Context, f queries.MetricFollow, r queries.ListFollowRecipientsRow,
	owner UserRef, ownerErr error, at time.Time, loc *time.Location) (status, reason string) {
	followFreq := insight.Frequency(f.Frequency)
	if r.UnsubscribedAt.Valid {
		return "skipped", reasonUnsubscribed
	}
	freq := followFreq
	if r.Frequency != nil && insight.Frequency(*r.Frequency).NoMoreOftenThan(followFreq) {
		freq = insight.Frequency(*r.Frequency)
	}
	if !dueFor(freq, followFreq, at, loc) {
		return "skipped", reasonNotDue
	}
	subject, target, st, why := s.resolve(ctx, f.SendAsOwner, owner, ownerErr,
		recipientRef{ID: r.ID, Kind: r.Kind, UserID: r.UserID, Email: r.Email, ChannelID: r.ChannelID})
	if st != "" {
		return st, why
	}
	msg := delivery.Message{
		ID: f.ID.String() + ":" + r.ID.String() + ":" + at.UTC().Format(time.RFC3339), Event: "digest.sent",
		Link: strings.TrimRight(s.deps.PublicURL, "/") + "/schedules",
	}
	foot := ""
	if r.Kind != string(RecipientChannel) {
		if tok, err := s.deps.Crypto.Decrypt(ctx, r.Token, followTokenAAD(r.ID)); err == nil {
			foot = "\nChange how often you get this digest, or unsubscribe: " + s.preferencesURL(string(tok)) + "\n"
		} else {
			return "failed", reasonUnavailable
		}
	} else {
		foot = "\nThis digest goes to a channel. Its owner can change the frequency or stop it in Kpivia: " + msg.Link + "\n"
	}
	if subject == nil {
		// Nobody to build the digest as: no numbers, only a pointer.
		msg.Subject = "Digest: " + f.Name
		msg.Text = "Your digest \"" + f.Name + "\" is ready. This message contains no data; open Kpivia to view it.\n" + foot
		reason = reasonNotice
	} else {
		sctx := s.deps.Directory.As(ctx, *subject)
		if err := s.deps.Checker.Require(sctx, authz.QueryBuilder); err != nil {
			return "skipped", reasonNoAccess
		}
		d, err := s.deps.Digests.Build(sctx, followSpec(f), freq, loc, at)
		switch {
		case errors.Is(err, authz.ErrDenied), errors.Is(err, semantic.ErrPolicyDenied):
			return "skipped", reasonNoAccess
		case errors.Is(err, insight.ErrInvalidRequest):
			return "skipped", reasonUnsupported
		case err != nil:
			logging.FromContext(ctx).WarnContext(ctx, "digest could not be built", "follow", f.ID.String())
			return "failed", reasonQueryFailed
		}
		msg.Subject = "Digest: " + d.Label + ", " + d.PeriodLabel()
		msg.Text = d.Text() + foot
	}
	if err := s.deps.Delivery.Deliver(ctx, target, msg); err != nil {
		var perm *delivery.PermanentError
		if errors.Is(err, delivery.ErrUnavailable) || errors.As(err, &perm) {
			return "skipped", reasonUnavailable
		}
		logging.FromContext(ctx).WarnContext(ctx, "digest delivery failed", "follow", f.ID.String(), "kind", r.Kind)
		return "failed", reasonDeliver
	}
	return "sent", reason
}
