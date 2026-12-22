// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
)

// TickInterval is how often due subscriptions are looked for.
const TickInterval = time.Minute

// TickArgs is the periodic job that enqueues due runs.
type TickArgs struct{}

// Kind implements river.JobArgs.
func (TickArgs) Kind() string { return "schedule.tick" }

// RunArgs runs one subscription run. It carries an ID only.
type RunArgs struct {
	RunID uuid.UUID `json:"run_id"`
}

// Kind implements river.JobArgs.
func (RunArgs) Kind() string { return "schedule.run" }

// InsertOpts limits retries; deliveries are idempotent per recipient.
func (RunArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 4} }

// Register adds the workers and the periodic tick to reg.
func Register(reg *jobs.Registry, s *Service) {
	jobs.Register(reg, &tickWorker{svc: s})
	jobs.Register(reg, &runWorker{svc: s})
	reg.Periodic(TickInterval, func() river.JobArgs { return TickArgs{} }, true)
}

type tickWorker struct {
	river.WorkerDefaults[TickArgs]
	svc *Service
}

func (w *tickWorker) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	_, err := w.svc.Tick(ctx)
	return err
}

type runWorker struct {
	river.WorkerDefaults[RunArgs]
	svc *Service
}

func (w *runWorker) Timeout(*river.Job[RunArgs]) time.Duration { return 15 * time.Minute }

func (w *runWorker) Work(ctx context.Context, j *river.Job[RunArgs]) error {
	return w.svc.Execute(ctx, j.Args.RunID)
}

// tickBatch bounds the subscriptions claimed at once.
const tickBatch = 100

// Tick enqueues a run for every due subscription and advances its schedule.
// A subscription that was due for a long time (the server was down) runs
// once, not once per missed occurrence.
func (s *Service) Tick(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		now := s.deps.Now()
		due, err := q.ClaimDueSubscriptions(ctx, queries.ClaimDueSubscriptionsParams{Now: now, MaxRows: tickBatch})
		if err != nil {
			return err
		}
		if len(due) == 0 {
			return nil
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
				logging.FromContext(ctx).WarnContext(ctx, "subscription schedule is invalid; it will not run again", "subscription", d.ID.String())
			}
			if err := q.AdvanceSubscription(ctx, queries.AdvanceSubscriptionParams{ID: d.ID, NextRunAt: tsOf(np), LastRunAt: now}); err != nil {
				return err
			}
			if !due {
				continue
			}
			runID, err := uuid.NewV7()
			if err != nil {
				return err
			}
			at := now
			if d.NextRunAt.Valid {
				at = d.NextRunAt.Time
			}
			if _, err := q.InsertRun(ctx, queries.InsertRunParams{ID: runID, SubscriptionID: d.ID, ScheduledFor: at, Trigger: "schedule"}); err != nil {
				return err
			}
			if _, err := enq.InsertTx(ctx, tx, RunArgs{RunID: runID}, nil); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// Delivery reasons recorded per recipient.
const (
	reasonNoAccess    = "no_access"
	reasonUnsupported = "unsupported"
	reasonQueryFailed = "query_failed"
	reasonUnavailable = "unavailable"
	reasonDeliver     = "delivery_failed"
	reasonNotice      = "notice_only"
	reasonInactive    = "inactive"
)

var errRetry = errors.New("schedule: some deliveries failed")

// Execute performs a run: it evaluates the question once per recipient, as
// that recipient, and delivers the result. Recipients already delivered in
// an earlier attempt are skipped.
func (s *Service) Execute(ctx context.Context, runID uuid.UUID) error {
	run, err := s.q.GetRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // subscription deleted meanwhile
	}
	if err != nil {
		return err
	}
	sub, err := s.q.GetSubscription(ctx, run.SubscriptionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.q.StartRun(ctx, runID); err != nil {
		return err
	}
	recips, err := s.q.ListRecipients(ctx, sub.ID)
	if err != nil {
		return err
	}
	done := map[uuid.UUID]string{}
	prior, err := s.q.ListDeliveries(ctx, runID)
	if err != nil {
		return err
	}
	for _, d := range prior {
		done[d.RecipientID] = d.Status
	}
	owner, ownerErr := s.deps.Directory.User(ctx, sub.OwnerID)
	var sent, failed, retry int
	for _, r := range recips {
		if st := done[r.ID]; st == "sent" || st == "skipped" {
			if st == "sent" {
				sent++
			}
			continue
		}
		status, reason := s.deliverOne(ctx, sub, run, r, owner, ownerErr)
		if err := s.q.UpsertDelivery(ctx, queries.UpsertDeliveryParams{
			ID: uuid.Must(uuid.NewV7()), RunID: runID, RecipientID: r.ID, Status: status, Reason: reason,
		}); err != nil {
			return err
		}
		_ = s.deps.Audit.Record(ctx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorSystem}, Action: "report.send",
			Target:  audit.Target{Type: "report_subscription", ID: sub.ID.String()},
			Outcome: map[bool]audit.Outcome{true: audit.Success, false: audit.Failure}[status != "failed"],
			Details: map[string]any{"run": runID.String(), "recipient": r.ID.String(), "kind": r.Kind, "status": status, "reason": reason, "format": sub.Format},
		})
		switch status {
		case "sent":
			sent++
		case "failed":
			failed++
			if reason == reasonDeliver || reason == reasonQueryFailed {
				retry++
			}
		}
	}
	final := "succeeded"
	switch {
	case failed > 0 && sent > 0:
		final = "partial"
	case failed > 0:
		final = "failed"
	}
	if err := s.q.FinishRun(ctx, queries.FinishRunParams{ID: runID, Status: final}); err != nil {
		return err
	}
	if retry > 0 {
		return fmt.Errorf("%w (%d)", errRetry, retry)
	}
	return nil
}

// recipientRef is a stored recipient of a subscription or an alert.
type recipientRef struct {
	ID        uuid.UUID
	Kind      string
	UserID    *uuid.UUID
	Email     *string
	ChannelID *uuid.UUID
}

// resolve decides whose permissions evaluate for r and where the message
// goes. A non-empty status means the recipient is skipped or failed.
func (s *Service) resolve(ctx context.Context, sendAsOwner bool, owner UserRef, ownerErr error, r recipientRef) (subject *UserRef, target delivery.Target, status, reason string) {
	asOwner := sendAsOwner && s.deps.AllowSendAsOwner && ownerErr == nil && owner.Active
	switch r.Kind {
	case string(RecipientUser):
		if r.UserID == nil {
			return nil, target, "skipped", reasonInactive
		}
		u, err := s.deps.Directory.User(ctx, *r.UserID)
		if err != nil || !u.Active {
			return nil, target, "skipped", reasonInactive
		}
		return &u, delivery.Target{Kind: delivery.KindEmail, Address: u.Email}, "", ""
	case string(RecipientEmail):
		addr := ""
		if r.Email != nil {
			addr = *r.Email
		}
		target = delivery.Target{Kind: delivery.KindEmail, Address: addr}
		// An address that belongs to an account is evaluated as that
		// account, whoever typed it in.
		u, ok, err := s.deps.Directory.UserByEmail(ctx, addr)
		switch {
		case err != nil:
			return nil, target, "failed", reasonUnavailable
		case ok && !u.Active:
			return nil, target, "skipped", reasonInactive
		case ok:
			return &u, target, "", ""
		case !s.domainAllowed(addr):
			return nil, target, "skipped", reasonNoAccess
		case asOwner:
			return &owner, target, "", ""
		}
		return nil, target, "", ""
	case string(RecipientChannel):
		if r.ChannelID == nil {
			return nil, target, "skipped", reasonInactive
		}
		ch, err := s.q.GetChannel(ctx, *r.ChannelID)
		if err != nil {
			return nil, target, "skipped", reasonInactive
		}
		sec, err := s.openChannel(ctx, ch)
		if err != nil {
			return nil, target, "failed", reasonUnavailable
		}
		target = delivery.Target{Kind: delivery.Kind(ch.Kind), URL: sec.URL, Secret: sec.Secret}
		if asOwner {
			return &owner, target, "", ""
		}
		return nil, target, "", ""
	}
	return nil, target, "skipped", reasonInactive
}

// deliverOne handles a single recipient and returns status and reason.
func (s *Service) deliverOne(ctx context.Context, sub queries.ReportSubscription, run queries.ReportRun,
	r queries.ListRecipientsRow, owner UserRef, ownerErr error) (status, reason string) {
	subject, target, st, why := s.resolve(ctx, sub.SendAsOwner, owner, ownerErr,
		recipientRef{ID: r.ID, Kind: r.Kind, UserID: r.UserID, Email: r.Email, ChannelID: r.ChannelID})
	if st != "" {
		return st, why
	}
	m := s.msgsForRecipient(ctx, r.UserID, r.Email)
	msg := delivery.Message{
		ID: run.ID.String() + ":" + r.ID.String(), Event: "report.delivered",
		Subject: fmt.Sprintf(m.reportSubject, sub.Name), Link: s.linkFor(sub.TargetKind, sub.TargetID),
	}
	if subject == nil {
		// Nobody to evaluate as: no data, only a pointer to the report.
		msg.Text = noticeText(m, sub)
		reason = reasonNotice
	} else {
		sctx := s.deps.Directory.As(ctx, *subject)
		if sub.TargetKind != TargetQuestion {
			text, atts, st, why := s.renderReport(sctx, m, sub)
			if st != "" {
				return st, why
			}
			msg.Text, msg.Attachments = text, atts
		} else {
			tbl, st, why := s.evaluate(sctx, sub.TargetID, sub.Format != FormatNone)
			if st != "" {
				return st, why
			}
			msg.Text, msg.Attachments = s.reportBody(m, sub, tbl)
		}
	}
	if err := s.deps.Delivery.Deliver(ctx, target, msg); err != nil {
		var perm *delivery.PermanentError
		if errors.Is(err, delivery.ErrUnavailable) || errors.As(err, &perm) {
			return "skipped", reasonUnavailable
		}
		logging.FromContext(ctx).WarnContext(ctx, "report delivery failed", "subscription", sub.ID.String(), "kind", r.Kind)
		return "failed", reasonDeliver
	}
	return "sent", reason
}

// evaluate runs the question as the subject in ctx. It returns a non-empty
// status when the recipient must not get the report.
func (s *Service) evaluate(ctx context.Context, targetID uuid.UUID, needExport bool) (*Table, string, string) {
	return s.evaluateMax(ctx, targetID, needExport, s.deps.MaxRows)
}

func (s *Service) evaluateMax(ctx context.Context, targetID uuid.UUID, needExport bool, maxRows int64) (*Table, string, string) {
	if err := s.deps.Checker.Require(ctx, authz.ContentRead); err != nil {
		return nil, "skipped", reasonNoAccess
	}
	if needExport {
		if err := s.deps.Checker.Require(ctx, authz.ExportDownload); err != nil {
			return nil, "skipped", reasonNoAccess
		}
	}
	item, err := s.deps.Content.GetItem(ctx, content.KindQuestion, targetID)
	if err != nil {
		return nil, "skipped", reasonNoAccess
	}
	tbl, err := s.deps.Runner.Run(ctx, item, maxRows)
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

// renderReport renders the report target as the subject in ctx and returns
// the message text and the PDF attachment. A non-empty status means the
// recipient must not get it.
func (s *Service) renderReport(ctx context.Context, m msgs, sub queries.ReportSubscription) (string, []delivery.Attachment, string, string) {
	if s.deps.Reports == nil {
		return "", nil, "skipped", reasonUnsupported
	}
	if err := s.deps.Checker.Require(ctx, authz.ContentRead); err != nil {
		return "", nil, "skipped", reasonNoAccess
	}
	if sub.Format != FormatNone {
		if err := s.deps.Checker.Require(ctx, authz.ExportDownload); err != nil {
			return "", nil, "skipped", reasonNoAccess
		}
	}
	kind := content.KindReport
	if sub.TargetKind == TargetDocument {
		kind = content.KindDocument
	}
	item, err := s.deps.Content.GetItem(ctx, kind, sub.TargetID)
	if err != nil {
		return "", nil, "skipped", reasonNoAccess
	}
	text := fmt.Sprintf(m.reportRan, sub.Name)
	if sub.Message != "" {
		text = sub.Message + "\n\n" + text
	}
	if sub.Format == FormatNone {
		return text, nil, "", ""
	}
	var (
		data  []byte
		name  string
		ctype string
		what  string
	)
	switch {
	case sub.TargetKind == TargetDocument:
		data, err = s.deps.Reports.RenderDocument(ctx, item)
		name, ctype, what = fileName(sub.Name, "pdf", s.deps.Now()), "application/pdf", m.filePDF
	case sub.Format == FormatCSV || sub.Format == FormatXLSX:
		var tbl *Table
		if tbl, err = s.deps.Reports.RenderTable(ctx, item); err == nil {
			if sub.Format == FormatCSV {
				data, err = tbl.CSV()
				name, ctype, what = fileName(sub.Name, "csv", s.deps.Now()), "text/csv", m.fileCSV
			} else {
				data, err = tbl.XLSX()
				name, ctype, what = fileName(sub.Name, "xlsx", s.deps.Now()), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", m.fileXLSX
			}
		}
	default:
		data, err = s.deps.Reports.RenderPDF(ctx, item)
		name, ctype, what = fileName(sub.Name, "pdf", s.deps.Now()), "application/pdf", m.filePDF
	}
	switch {
	case errors.Is(err, authz.ErrDenied):
		return "", nil, "skipped", reasonNoAccess
	case err != nil:
		return "", nil, "failed", reasonQueryFailed
	}
	if int64(len(data)) > s.deps.MaxAttachmentBytes {
		return text + m.tooLarge, nil, "", ""
	}
	return text + fmt.Sprintf(m.attachedAs, what), []delivery.Attachment{{
		Name: name, ContentType: ctype, Data: data,
	}}, "", ""
}

func noticeText(m msgs, sub queries.ReportSubscription) string {
	t := fmt.Sprintf(m.notice, sub.Name)
	if sub.Message != "" {
		t = sub.Message + "\n\n" + t
	}
	return t
}

func (s *Service) linkFor(kind string, id uuid.UUID) string {
	if kind == TargetReport || kind == TargetDocument {
		if s.deps.PublicURL == "" {
			return ""
		}
		return strings.TrimRight(s.deps.PublicURL, "/") + "/" + kind + "s/" + id.String()
	}
	return s.link(id)
}

func (s *Service) link(id uuid.UUID) string {
	if s.deps.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(s.deps.PublicURL, "/") + "/questions/" + id.String()
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func fileName(name, ext string, at time.Time) string {
	n := strings.Trim(unsafeName.ReplaceAllString(name, "-"), "-.")
	if n == "" {
		n = "report"
	}
	if len(n) > 60 {
		n = n[:60]
	}
	return n + "-" + at.UTC().Format("2006-01-02") + "." + ext
}

func (s *Service) reportBody(m msgs, sub queries.ReportSubscription, t *Table) (string, []delivery.Attachment) {
	text := fmt.Sprintf(m.rows, t.rowCount())
	if t.Truncated {
		text += m.truncated
	}
	if sub.Message != "" {
		text = sub.Message + "\n\n" + text
	}
	var (
		data []byte
		err  error
		att  delivery.Attachment
	)
	switch sub.Format {
	case FormatCSV:
		data, err = t.CSV()
		att = delivery.Attachment{Name: fileName(sub.Name, "csv", s.deps.Now()), ContentType: "text/csv"}
	case FormatXLSX:
		data, err = t.XLSX()
		att = delivery.Attachment{Name: fileName(sub.Name, "xlsx", s.deps.Now()), ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}
	default:
		return text, nil
	}
	if err != nil {
		return text + m.fileFailed, nil
	}
	if int64(len(data)) > s.deps.MaxAttachmentBytes {
		return text + m.fileTooLarge, nil
	}
	att.Data = data
	return text, []delivery.Attachment{att}
}

// riverEnqueuer adapts the client found in a worker's context.
type riverEnqueuer struct{ c *river.Client[pgx.Tx] }

func (r riverEnqueuer) Insert(ctx context.Context, a river.JobArgs, o *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return r.c.Insert(ctx, a, o)
}

func (r riverEnqueuer) InsertTx(ctx context.Context, tx pgx.Tx, a river.JobArgs, o *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	return r.c.InsertTx(ctx, tx, a, o)
}
