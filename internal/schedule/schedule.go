// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
)

// Errors returned by the Service.
var (
	ErrNotFound = errors.New("schedule: not found")
	ErrInvalid  = errors.New("schedule: invalid input")
	ErrConflict = errors.New("schedule: conflict")
)

// Limits.
const (
	MaxRecipients = 50
	MaxNameLen    = 200
	MaxMessageLen = 2000
)

// Formats of the attached file.
const (
	FormatNone = "none"
	FormatCSV  = "csv"
	FormatXLSX = "xlsx"
	FormatPDF  = "pdf"
)

// Target kinds of a subscription; dashboards join later.
const (
	TargetQuestion = "question"
	TargetReport   = "report"
	TargetDocument = "document"
)

// UserRef identifies an account.
type UserRef struct {
	ID     uuid.UUID
	Email  string
	Name   string
	Active bool
	// FormatRegion is the person's number and date format region; empty
	// follows the default.
	FormatRegion string
	// Language is the person's chosen interface language; empty means not
	// chosen (the instance default applies).
	Language string
}

// Directory looks up accounts and acts as them. The composition root
// implements it on top of internal/auth.
type Directory interface {
	User(ctx context.Context, id uuid.UUID) (UserRef, error)
	// UserByEmail returns the account with this address, if any.
	UserByEmail(ctx context.Context, email string) (UserRef, bool, error)
	// As returns ctx with u as the authenticated subject, so that
	// permission checks and queries evaluate as u.
	As(ctx context.Context, u UserRef) context.Context
}

// Enqueuer inserts River jobs; *jobs.Client implements it.
type Enqueuer interface {
	Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Deps are the service's collaborators.
type Deps struct {
	DB        *pgxpool.Pool
	Checker   authz.Checker
	Subject   authz.SubjectFunc
	Content   *content.Service
	Directory Directory
	Runner    Runner
	// Digests builds metric digests; nil disables metric follows.
	Digests DigestBuilder
	// Materialiser loads results into uploads tables; optional.
	Materialiser Materialiser
	Delivery     delivery.Delivery
	Crypto       *crypto.Service
	Audit        audit.Recorder
	Logger       *slog.Logger
	// PublicURL builds links in messages; may be empty.
	PublicURL string
	// DefaultLanguage is the language of messages to recipients who have not
	// chosen one; empty means English.
	DefaultLanguage string
	// MaxAttachmentBytes: larger results are sent as a link only.
	MaxAttachmentBytes int64
	// MaxRows caps the rows of one evaluation.
	MaxRows int64
	// AllowSendAsOwner is the instance switch for owner-evaluated delivery
	// (KPIVIA_SCHEDULE_SEND_AS_OWNER); off by default.
	AllowSendAsOwner bool
	// Reports renders paginated reports for subscriptions that target one;
	// nil leaves report targets unavailable.
	Reports ReportRenderer
	// EmailEnabled tells whether email recipients can be used.
	EmailEnabled bool
	// AllowedEmailDomains limits addresses without an account to these
	// domains (KPIVIA_SCHEDULE_ALLOWED_EMAIL_DOMAINS); empty allows any.
	AllowedEmailDomains []string
	Now                 func() time.Time
}

// Service manages subscriptions, channels and runs.
type Service struct {
	deps Deps
	q    *queries.Queries
	jobs Enqueuer
}

// New returns a service.
func New(d Deps) *Service {
	if d.Audit == nil {
		d.Audit = audit.Nop{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.MaxRows <= 0 {
		d.MaxRows = 100_000
	}
	if d.MaxAttachmentBytes <= 0 {
		d.MaxAttachmentBytes = 10 << 20
	}
	return &Service{deps: d, q: queries.New(d.DB)}
}

// UseJobs sets the job client, created after the workers were registered.
func (s *Service) UseJobs(j Enqueuer) { s.jobs = j }

// RecipientKind says how a recipient is addressed.
type RecipientKind string

// Recipient kinds.
const (
	RecipientUser    RecipientKind = "user"
	RecipientEmail   RecipientKind = "email"
	RecipientChannel RecipientKind = "channel"
)

// RecipientInput is a recipient in a request.
type RecipientInput struct {
	Kind      RecipientKind
	UserID    *uuid.UUID
	Email     string
	ChannelID *uuid.UUID
}

// Recipient is a stored recipient. Label is for display only.
type Recipient struct {
	ID        uuid.UUID
	Kind      RecipientKind
	UserID    *uuid.UUID
	Email     string
	ChannelID *uuid.UUID
	Label     string
}

// Input creates or replaces the settings of a subscription.
type Input struct {
	Name string
	// TargetKind is question (the default) or report. Ignored on update.
	TargetKind  string
	TargetID    uuid.UUID
	Cron        string
	Rule        *Rule // instead of Cron
	Timezone    string
	Format      string
	Message     string
	SendAsOwner bool
	Enabled     bool
	Recipients  []RecipientInput
}

// Subscription is a report subscription.
type Subscription struct {
	ID          uuid.UUID
	OwnerID     uuid.UUID
	Name        string
	TargetKind  string
	TargetID    uuid.UUID
	Cron        string
	Rule        *Rule
	Timezone    string
	Format      string
	Message     string
	SendAsOwner bool
	Enabled     bool
	NextRunAt   *time.Time
	LastRunAt   *time.Time
	Recipients  []Recipient
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func ptrTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

func tsOf(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func toSubscription(r queries.ReportSubscription) Subscription {
	return Subscription{
		ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, TargetKind: r.TargetKind, TargetID: r.TargetID,
		Cron: r.Cron, Rule: parseRule(r.Rule), Timezone: r.Timezone, Format: r.Format, Message: r.Message, SendAsOwner: r.SendAsOwner,
		Enabled: r.Enabled, NextRunAt: ptrTime(r.NextRunAt), LastRunAt: ptrTime(r.LastRunAt),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (s *Service) caller(ctx context.Context) (authz.Subject, error) {
	if s.deps.Subject == nil {
		return authz.Subject{}, authz.ErrDenied
	}
	sub, ok := s.deps.Subject(ctx)
	if !ok {
		return authz.Subject{}, authz.ErrDenied
	}
	return sub, nil
}

func (s *Service) isAdmin(ctx context.Context) bool {
	return s.deps.Checker.Require(ctx, authz.SchedulesAdmin) == nil
}

func (s *Service) actor(ctx context.Context) audit.Actor {
	sub, ok := s.deps.Subject(ctx)
	if !ok {
		return audit.Actor{Type: audit.ActorAnonymous}
	}
	return audit.Actor{Type: audit.ActorUser, ID: sub.UserID.String()}
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, actor audit.Actor, action, typ string, id uuid.UUID, details map[string]any) error {
	e := audit.Event{Actor: actor, Action: action, Target: audit.Target{Type: typ, ID: id.String()}, Outcome: audit.Success, Details: details}
	if r, ok := s.deps.Audit.(audit.TxRecorder); ok && tx != nil {
		return r.RecordTx(ctx, tx, e)
	}
	return s.deps.Audit.Record(ctx, e)
}

// validate checks in for the caller and returns the first run time.
func (s *Service) validate(ctx context.Context, in *Input, prev *Subscription) (*time.Time, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > MaxNameLen {
		return nil, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalid, MaxNameLen)
	}
	if len([]rune(in.Message)) > MaxMessageLen {
		return nil, fmt.Errorf("%w: message is too long", ErrInvalid)
	}
	if prev != nil {
		in.TargetKind = prev.TargetKind
	}
	switch in.TargetKind {
	case "":
		in.TargetKind = TargetQuestion
	case TargetQuestion, TargetReport, TargetDocument:
	default:
		return nil, fmt.Errorf("%w: target kind must be question, report or document", ErrInvalid)
	}
	switch {
	case in.TargetKind == TargetReport && (in.Format == FormatNone || in.Format == FormatPDF || in.Format == FormatCSV || in.Format == FormatXLSX):
	case in.TargetKind == TargetQuestion && (in.Format == FormatNone || in.Format == FormatCSV || in.Format == FormatXLSX):
	case in.TargetKind == TargetDocument && (in.Format == FormatNone || in.Format == FormatPDF):
	case in.TargetKind == TargetDocument:
		return nil, fmt.Errorf("%w: a document is sent as pdf or not as a file", ErrInvalid)
	case in.TargetKind == TargetReport:
		return nil, fmt.Errorf("%w: a report is sent as pdf, csv or xlsx, or not as a file", ErrInvalid)
	default:
		return nil, fmt.Errorf("%w: format must be none, csv or xlsx", ErrInvalid)
	}
	if in.Format != FormatNone {
		if err := s.deps.Checker.Require(ctx, authz.ExportDownload); err != nil {
			return nil, err
		}
	}
	if in.SendAsOwner && (prev == nil || !prev.SendAsOwner) {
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
	kind, label := content.KindQuestion, "question"
	if in.TargetKind == TargetReport {
		if s.deps.Reports == nil {
			return nil, fmt.Errorf("%w: reports cannot be scheduled on this server", ErrInvalid)
		}
		kind, label = content.KindReport, "report"
	}
	if in.TargetKind == TargetDocument {
		if s.deps.Reports == nil {
			return nil, fmt.Errorf("%w: documents cannot be scheduled on this server", ErrInvalid)
		}
		kind, label = content.KindDocument, "document"
	}
	if _, err := s.deps.Content.GetItem(ctx, kind, in.TargetID); err != nil {
		if errors.Is(err, content.ErrNotFound) {
			return nil, fmt.Errorf("%w: %s not found", ErrInvalid, label)
		}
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

func (s *Service) validateRecipient(ctx context.Context, r *RecipientInput) error {
	switch r.Kind {
	case RecipientUser:
		if r.UserID == nil {
			return fmt.Errorf("%w: user recipient needs userId", ErrInvalid)
		}
		u, err := s.deps.Directory.User(ctx, *r.UserID)
		if err != nil || !u.Active {
			return fmt.Errorf("%w: user not found", ErrInvalid)
		}
	case RecipientEmail:
		if !s.deps.EmailEnabled {
			return fmt.Errorf("%w: email is not configured on this server", ErrInvalid)
		}
		a, err := mail.ParseAddress(r.Email)
		if err != nil || a.Address != r.Email || len(r.Email) > 254 {
			return fmt.Errorf("%w: invalid email address", ErrInvalid)
		}
		r.Email = strings.ToLower(r.Email)
		if _, known, err := s.deps.Directory.UserByEmail(ctx, r.Email); err != nil {
			return err
		} else if !known && !s.domainAllowed(r.Email) {
			return fmt.Errorf("%w: email domain is not allowed for recipients without an account", ErrInvalid)
		}
	case RecipientChannel:
		if r.ChannelID == nil {
			return fmt.Errorf("%w: channel recipient needs channelId", ErrInvalid)
		}
		if _, err := s.q.GetChannel(ctx, *r.ChannelID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: channel not found", ErrInvalid)
			}
			return err
		}
	default:
		return fmt.Errorf("%w: recipient kind must be user, email or channel", ErrInvalid)
	}
	return nil
}

func (s *Service) writeRecipients(ctx context.Context, q *queries.Queries, id uuid.UUID, rs []RecipientInput) error {
	if err := q.DeleteRecipients(ctx, id); err != nil {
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
		rid, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := q.InsertRecipient(ctx, queries.InsertRecipientParams{
			ID: rid, SubscriptionID: id, Kind: string(r.Kind), UserID: r.UserID, Email: email, ChannelID: r.ChannelID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Create stores a subscription owned by the caller.
func (s *Service) Create(ctx context.Context, in Input) (Subscription, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return Subscription{}, err
	}
	if err := s.deps.Checker.Require(ctx, authz.SchedulesManage); err != nil {
		return Subscription{}, err
	}
	next, err := s.validate(ctx, &in, nil)
	if err != nil {
		return Subscription{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Subscription{}, err
	}
	var out Subscription
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.InsertSubscription(ctx, queries.InsertSubscriptionParams{
			ID: id, OwnerID: sub.UserID, Name: in.Name, TargetKind: in.TargetKind, TargetID: in.TargetID,
			Cron: in.Cron, Timezone: in.Timezone, Format: in.Format, Message: in.Message,
			SendAsOwner: in.SendAsOwner, Enabled: in.Enabled, NextRunAt: tsOf(next), Rule: storedRule(in.Rule),
		})
		if err != nil {
			return err
		}
		if err := s.writeRecipients(ctx, q, id, in.Recipients); err != nil {
			return err
		}
		out = toSubscription(row)
		return s.record(ctx, tx, s.actor(ctx), "schedule.create", "report_subscription", id, map[string]any{
			"target": in.TargetID.String(), "recipients": len(in.Recipients), "send_as_owner": in.SendAsOwner, "format": in.Format,
		})
	})
	if err != nil {
		return Subscription{}, err
	}
	out.Recipients, err = s.recipients(ctx, id)
	return out, err
}

// load returns the subscription if the caller owns it or administers
// schedules; others get ErrNotFound.
func (s *Service) load(ctx context.Context, q *queries.Queries, id uuid.UUID) (queries.ReportSubscription, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return queries.ReportSubscription{}, err
	}
	row, err := q.GetSubscription(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, err
	}
	if row.OwnerID != sub.UserID && !s.isAdmin(ctx) {
		return queries.ReportSubscription{}, ErrNotFound
	}
	return row, nil
}

func (s *Service) recipients(ctx context.Context, id uuid.UUID) ([]Recipient, error) {
	rows, err := s.q.ListRecipients(ctx, id)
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

// Get returns one subscription.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Subscription, error) {
	row, err := s.load(ctx, s.q, id)
	if err != nil {
		return Subscription{}, err
	}
	out := toSubscription(row)
	out.Recipients, err = s.recipients(ctx, id)
	return out, err
}

// List returns the caller's subscriptions, or everyone's when all is set and
// the caller administers schedules.
func (s *Service) List(ctx context.Context, all bool) ([]Subscription, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return nil, err
	}
	var owner *uuid.UUID
	if !all || !s.isAdmin(ctx) {
		owner = &sub.UserID
	}
	rows, err := s.q.ListSubscriptions(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]Subscription, len(rows))
	for i, r := range rows {
		out[i] = toSubscription(r)
		if out[i].Recipients, err = s.recipients(ctx, r.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Update replaces the settings of a subscription. The target cannot change.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in Input) (Subscription, error) {
	cur, err := s.load(ctx, s.q, id)
	if err != nil {
		return Subscription{}, err
	}
	prev := toSubscription(cur)
	in.TargetID = cur.TargetID
	next, err := s.validate(ctx, &in, &prev)
	if err != nil {
		return Subscription{}, err
	}
	var out Subscription
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.UpdateSubscription(ctx, queries.UpdateSubscriptionParams{
			ID: id, Name: in.Name, Cron: in.Cron, Timezone: in.Timezone, Format: in.Format, Message: in.Message,
			SendAsOwner: in.SendAsOwner, Enabled: in.Enabled, NextRunAt: tsOf(next), Rule: storedRule(in.Rule),
		})
		if err != nil {
			return err
		}
		if err := s.writeRecipients(ctx, q, id, in.Recipients); err != nil {
			return err
		}
		out = toSubscription(row)
		return s.record(ctx, tx, s.actor(ctx), "schedule.update", "report_subscription", id, map[string]any{
			"recipients": len(in.Recipients), "send_as_owner": in.SendAsOwner, "enabled": in.Enabled, "format": in.Format,
		})
	})
	if err != nil {
		return Subscription{}, err
	}
	out.Recipients, err = s.recipients(ctx, id)
	return out, err
}

// Delete removes a subscription and its history.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if _, err := s.load(ctx, s.q, id); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		if _, err := s.q.WithTx(tx).DeleteSubscription(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "schedule.delete", "report_subscription", id, nil)
	})
}

// Run is one execution of a subscription.
type Run struct {
	ID           uuid.UUID
	ScheduledFor time.Time
	Trigger      string
	Status       string
	StartedAt    *time.Time
	FinishedAt   *time.Time
	Deliveries   []DeliveryResult
}

// DeliveryResult is the outcome for one recipient.
type DeliveryResult struct {
	RecipientID uuid.UUID
	Status      string
	Reason      string
}

// Runs lists the latest runs of a subscription with their outcomes.
func (s *Service) Runs(ctx context.Context, id uuid.UUID, limit int) ([]Run, error) {
	if _, err := s.load(ctx, s.q, id); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.q.ListRuns(ctx, queries.ListRunsParams{SubscriptionID: id, Limit: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]Run, len(rows))
	for i, r := range rows {
		out[i] = Run{ID: r.ID, ScheduledFor: r.ScheduledFor, Trigger: r.Trigger, Status: r.Status,
			StartedAt: ptrTime(r.StartedAt), FinishedAt: ptrTime(r.FinishedAt)}
		ds, err := s.q.ListDeliveries(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		for _, d := range ds {
			out[i].Deliveries = append(out[i].Deliveries, DeliveryResult{RecipientID: d.RecipientID, Status: d.Status, Reason: d.Reason})
		}
	}
	return out, nil
}

// RunNow queues an immediate run of a subscription.
func (s *Service) RunNow(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	if _, err := s.load(ctx, s.q, id); err != nil {
		return uuid.Nil, err
	}
	if s.jobs == nil {
		return uuid.Nil, errors.New("schedule: job queue unavailable")
	}
	runID, err := s.enqueue(ctx, s.q, id, s.deps.Now(), "manual")
	if err != nil {
		return uuid.Nil, err
	}
	return runID, s.record(ctx, nil, s.actor(ctx), "schedule.run", "report_subscription", id, map[string]any{"trigger": "manual"})
}

func (s *Service) enqueue(ctx context.Context, q *queries.Queries, id uuid.UUID, at time.Time, trigger string) (uuid.UUID, error) {
	runID, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := q.InsertRun(ctx, queries.InsertRunParams{ID: runID, SubscriptionID: id, ScheduledFor: at, Trigger: trigger}); err != nil {
		return uuid.Nil, err
	}
	if _, err := s.jobs.Insert(ctx, RunArgs{RunID: runID}, nil); err != nil {
		return uuid.Nil, err
	}
	return runID, nil
}

// channelSecrets is what a channel's encrypted blob holds.
type channelSecrets struct {
	URL    string `json:"url"`
	Secret string `json:"secret,omitempty"`
}

func channelAAD(id uuid.UUID) []byte { return []byte("delivery_channel:" + id.String() + ":secrets") }

// Channel is a Slack, Teams or webhook destination; secrets are never
// returned.
type Channel struct {
	ID        uuid.UUID
	Name      string
	Kind      delivery.Kind
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ChannelInput creates or updates a channel. An empty URL on update keeps the
// stored one; an empty Secret keeps the stored secret.
type ChannelInput struct {
	Name   string
	Kind   delivery.Kind
	URL    string
	Secret string
}

func toChannel(r queries.DeliveryChannel) Channel {
	return Channel{ID: r.ID, Name: r.Name, Kind: delivery.Kind(r.Kind), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func (s *Service) requireAdmin(ctx context.Context) error {
	if _, err := s.caller(ctx); err != nil {
		return err
	}
	return s.deps.Checker.Require(ctx, authz.SchedulesAdmin)
}

func checkChannelInput(in ChannelInput, create bool) error {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > 100 {
		return fmt.Errorf("%w: name must have 1 to 100 characters", ErrInvalid)
	}
	if in.Kind != delivery.KindSlack && in.Kind != delivery.KindTeams && in.Kind != delivery.KindWebhook {
		return fmt.Errorf("%w: kind must be slack, teams or webhook", ErrInvalid)
	}
	if create || in.URL != "" {
		if err := (delivery.Target{Kind: in.Kind, URL: in.URL}).Validate(); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	}
	if in.Secret != "" && in.Kind != delivery.KindWebhook {
		return fmt.Errorf("%w: only webhooks have a signing secret", ErrInvalid)
	}
	if len(in.Secret) > 256 {
		return fmt.Errorf("%w: secret is too long", ErrInvalid)
	}
	return nil
}

// CreateChannel adds a channel. Needs schedules.admin.
func (s *Service) CreateChannel(ctx context.Context, in ChannelInput) (Channel, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return Channel{}, err
	}
	if err := checkChannelInput(in, true); err != nil {
		return Channel{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Channel{}, err
	}
	blob, err := s.sealChannel(ctx, id, channelSecrets{URL: in.URL, Secret: in.Secret})
	if err != nil {
		return Channel{}, err
	}
	var out Channel
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).InsertChannel(ctx, queries.InsertChannelParams{
			ID: id, Name: strings.TrimSpace(in.Name), Kind: string(in.Kind), Secrets: blob, CreatedBy: s.actor(ctx).ID,
		})
		if err != nil {
			return err
		}
		out = toChannel(row)
		return s.record(ctx, tx, s.actor(ctx), "delivery.channel.create", "delivery_channel", id, map[string]any{"kind": string(in.Kind)})
	})
	return out, mapChannelErr(err)
}

func mapChannelErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "delivery_channels_name_key") {
		return fmt.Errorf("%w: a channel with this name exists", ErrConflict)
	}
	return err
}

func (s *Service) sealChannel(ctx context.Context, id uuid.UUID, c channelSecrets) ([]byte, error) {
	raw, err := json.Marshal(c) //nolint:gosec // sealed with internal/crypto before it is stored
	if err != nil {
		return nil, err
	}
	return s.deps.Crypto.Encrypt(ctx, raw, channelAAD(id))
}

func (s *Service) openChannel(ctx context.Context, r queries.DeliveryChannel) (channelSecrets, error) {
	var c channelSecrets
	raw, err := s.deps.Crypto.Decrypt(ctx, r.Secrets, channelAAD(r.ID))
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(raw, &c)
}

// UpdateChannel renames a channel and optionally replaces its URL or secret.
func (s *Service) UpdateChannel(ctx context.Context, id uuid.UUID, in ChannelInput) (Channel, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return Channel{}, err
	}
	cur, err := s.q.GetChannel(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	if err != nil {
		return Channel{}, err
	}
	in.Kind = delivery.Kind(cur.Kind) // the kind cannot change
	if err := checkChannelInput(in, false); err != nil {
		return Channel{}, err
	}
	sec, err := s.openChannel(ctx, cur)
	if err != nil {
		return Channel{}, err
	}
	if in.URL != "" {
		sec.URL = in.URL
	}
	if in.Secret != "" {
		sec.Secret = in.Secret
	}
	blob, err := s.sealChannel(ctx, id, sec)
	if err != nil {
		return Channel{}, err
	}
	var out Channel
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).UpdateChannel(ctx, queries.UpdateChannelParams{ID: id, Name: strings.TrimSpace(in.Name), Secrets: blob})
		if err != nil {
			return err
		}
		out = toChannel(row)
		return s.record(ctx, tx, s.actor(ctx), "delivery.channel.update", "delivery_channel", id, map[string]any{
			"url_changed": in.URL != "", "secret_changed": in.Secret != "",
		})
	})
	return out, mapChannelErr(err)
}

// DeleteChannel removes a channel and the recipients that used it.
func (s *Service) DeleteChannel(ctx context.Context, id uuid.UUID) error {
	if err := s.requireAdmin(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).DeleteChannel(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.record(ctx, tx, s.actor(ctx), "delivery.channel.delete", "delivery_channel", id, nil)
	})
}

// Channels lists channels (names and kinds only) for anyone who can manage
// schedules, so that they can pick one.
func (s *Service) Channels(ctx context.Context) ([]Channel, error) {
	if _, err := s.caller(ctx); err != nil {
		return nil, err
	}
	if err := s.deps.Checker.Require(ctx, authz.SchedulesManage); err != nil {
		return nil, err
	}
	rows, err := s.q.ListChannels(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Channel, len(rows))
	for i, r := range rows {
		out[i] = toChannel(r)
	}
	return out, nil
}

// Settings describes what this server offers.
type Settings struct {
	EmailEnabled       bool
	SendAsOwnerAllowed bool
	MaxRecipients      int
}

// Settings returns the capabilities for the UI.
func (s *Service) Settings() Settings {
	return Settings{EmailEnabled: s.deps.EmailEnabled, SendAsOwnerAllowed: s.deps.AllowSendAsOwner, MaxRecipients: MaxRecipients}
}

// domainAllowed tells whether an address without an account may receive
// reports under the configured domain allow-list.
func (s *Service) domainAllowed(addr string) bool {
	if len(s.deps.AllowedEmailDomains) == 0 {
		return true
	}
	i := strings.LastIndexByte(addr, '@')
	if i < 0 {
		return false
	}
	dom := strings.ToLower(addr[i+1:])
	for _, d := range s.deps.AllowedEmailDomains {
		if d == dom {
			return true
		}
	}
	return false
}
