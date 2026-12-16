// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/insight"
	"github.com/AxelBroberg/kpivia/internal/schedule/queries"
)

// Follow limits.
const (
	MaxFollowFilters = 20
	MaxFollowDims    = 10
	maxFieldLen      = 300
)

// FollowSpec is what a follow asks for, without scheduling or recipients.
type FollowSpec struct {
	Measure       string
	TimeDimension string
	// Filters are semantic filters, as JSON: [{"field","op","values"}].
	Filters    json.RawMessage
	Segments   []string
	Dimensions []string
}

// DigestBuilder builds digests and checks follows against the semantic
// layer. The composition root implements it on the semantic query path:
// Build runs entirely as the subject in ctx, so the digest never exceeds
// that subject's data access.
type DigestBuilder interface {
	// Validate checks that the measure and time dimension exist and are of
	// the right type, as the caller.
	Validate(ctx context.Context, spec FollowSpec) error
	// Build computes the digest for the subject in ctx.
	Build(ctx context.Context, spec FollowSpec, f insight.Frequency, loc *time.Location, now time.Time) (*insight.Digest, error)
}

// FollowInput creates or replaces the settings of a follow.
type FollowInput struct {
	Name string
	FollowSpec
	Frequency   insight.Frequency
	Hour        int
	Timezone    string
	SendAsOwner bool
	Enabled     bool
	// Recipients may be empty, which means the caller alone.
	Recipients []RecipientInput
}

// FollowRecipient is a stored recipient with their own choices.
type FollowRecipient struct {
	Recipient
	// Frequency is the recipient's own, lower, frequency; empty follows the
	// follow's.
	Frequency    insight.Frequency
	Unsubscribed bool
}

// Follow is a followed metric.
type Follow struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Name    string
	FollowSpec
	Frequency   insight.Frequency
	Hour        int
	Timezone    string
	SendAsOwner bool
	Enabled     bool
	NextRunAt   *time.Time
	LastRunAt   *time.Time
	Recipients  []FollowRecipient
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func toFollow(r queries.MetricFollow) Follow {
	f := Follow{
		ID: r.ID, OwnerID: r.OwnerID, Name: r.Name,
		FollowSpec: FollowSpec{Measure: r.Measure, TimeDimension: r.TimeDimension, Filters: r.Filters},
		Frequency:  insight.Frequency(r.Frequency), Hour: int(r.Hour), Timezone: r.Timezone,
		SendAsOwner: r.SendAsOwner, Enabled: r.Enabled, NextRunAt: ptrTime(r.NextRunAt), LastRunAt: ptrTime(r.LastRunAt),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	_ = json.Unmarshal(r.Segments, &f.Segments)
	_ = json.Unmarshal(r.Dimensions, &f.Dimensions)
	if f.Segments == nil {
		f.Segments = []string{}
	}
	if f.Dimensions == nil {
		f.Dimensions = []string{}
	}
	return f
}

// followCron is the schedule of a follow: daily, every Monday, or the 1st.
func followCron(f insight.Frequency, hour int) string {
	switch f {
	case insight.Weekly:
		return fmt.Sprintf("0 %d * * 1", hour)
	case insight.Monthly:
		return fmt.Sprintf("0 %d 1 * *", hour)
	}
	return fmt.Sprintf("0 %d * * *", hour)
}

func (s *Service) validateFollow(ctx context.Context, in *FollowInput, prevSendAsOwner bool) (*time.Time, error) {
	if s.deps.Digests == nil {
		return nil, fmt.Errorf("%w: digests are not available on this server", ErrInvalid)
	}
	if s.deps.PublicURL == "" {
		return nil, fmt.Errorf("%w: KPIVIA_PUBLIC_URL must be set so that every digest can carry its unsubscribe and frequency links", ErrInvalid)
	}
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > MaxNameLen {
		return nil, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalid, MaxNameLen)
	}
	if !in.Frequency.Valid() {
		return nil, fmt.Errorf("%w: frequency must be daily, weekly or monthly", ErrInvalid)
	}
	if in.Hour < 0 || in.Hour > 23 {
		return nil, fmt.Errorf("%w: hour must be between 0 and 23", ErrInvalid)
	}
	if len(in.Measure) < 3 || len(in.Measure) > maxFieldLen || len(in.TimeDimension) < 3 || len(in.TimeDimension) > maxFieldLen {
		return nil, fmt.Errorf("%w: measure and time dimension are required", ErrInvalid)
	}
	if len(in.Segments) > MaxFollowFilters || len(in.Dimensions) > MaxFollowDims {
		return nil, fmt.Errorf("%w: too many segments or dimensions", ErrInvalid)
	}
	if len(in.Filters) == 0 {
		in.Filters = json.RawMessage("[]")
	}
	var fs []struct {
		Field  string `json:"field"`
		Op     string `json:"op"`
		Values []any  `json:"values"`
	}
	if err := json.Unmarshal(in.Filters, &fs); err != nil || len(fs) > MaxFollowFilters {
		return nil, fmt.Errorf("%w: filters must be a list of at most %d {field, op, values}", ErrInvalid, MaxFollowFilters)
	}
	for _, f := range fs {
		if f.Field == "" || f.Op == "" {
			return nil, fmt.Errorf("%w: every filter needs a field and an op", ErrInvalid)
		}
	}
	if in.SendAsOwner && !prevSendAsOwner {
		if !s.deps.AllowSendAsOwner {
			return nil, fmt.Errorf("%w: send as owner is disabled on this server", ErrInvalid)
		}
		if err := s.deps.Checker.Require(ctx, authz.SchedulesAdmin); err != nil {
			return nil, err
		}
	}
	if len(in.Recipients) > MaxRecipients {
		return nil, fmt.Errorf("%w: at most %d recipients", ErrInvalid, MaxRecipients)
	}
	for i := range in.Recipients {
		if err := s.validateRecipient(ctx, &in.Recipients[i]); err != nil {
			return nil, err
		}
	}
	if err := s.deps.Digests.Validate(ctx, in.FollowSpec); err != nil {
		return nil, err
	}
	next, err := Next(followCron(in.Frequency, in.Hour), in.Timezone, s.deps.Now())
	if err != nil {
		return nil, err
	}
	if !in.Enabled {
		return nil, nil
	}
	return &next, nil
}

func followToken(recipient uuid.UUID) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return recipient.String() + "." + base64.RawURLEncoding.EncodeToString(b), nil
}

func followTokenAAD(id uuid.UUID) []byte { return []byte("follow_recipient:" + id.String() + ":token") }

func recipientKey(r RecipientInput) string {
	key := string(r.Kind) + "|" + r.Email
	if r.UserID != nil {
		key += r.UserID.String()
	}
	if r.ChannelID != nil {
		key += r.ChannelID.String()
	}
	return key
}

// writeFollowRecipients makes the stored recipients equal rs. Recipients that
// stay keep their id, token and own choices, so editing a follow never
// re-subscribes someone who unsubscribed.
func (s *Service) writeFollowRecipients(ctx context.Context, q *queries.Queries, id uuid.UUID, rs []RecipientInput) error {
	cur, err := q.ListFollowRecipients(ctx, id)
	if err != nil {
		return err
	}
	have := map[string]uuid.UUID{}
	for _, c := range cur {
		in := RecipientInput{Kind: RecipientKind(c.Kind), UserID: c.UserID, ChannelID: c.ChannelID}
		if c.Email != nil {
			in.Email = *c.Email
		}
		have[recipientKey(in)] = c.ID
	}
	want := map[string]bool{}
	for _, r := range rs {
		key := recipientKey(r)
		if want[key] {
			continue
		}
		want[key] = true
		if _, ok := have[key]; ok {
			continue
		}
		rid, err := uuid.NewV7()
		if err != nil {
			return err
		}
		tok, err := followToken(rid)
		if err != nil {
			return err
		}
		sealed, err := s.deps.Crypto.Encrypt(ctx, []byte(tok), followTokenAAD(rid))
		if err != nil {
			return err
		}
		var email *string
		if r.Kind == RecipientEmail {
			email = &r.Email
		}
		if err := q.InsertFollowRecipient(ctx, queries.InsertFollowRecipientParams{
			ID: rid, FollowID: id, Kind: string(r.Kind), UserID: r.UserID, Email: email, ChannelID: r.ChannelID, Token: sealed,
		}); err != nil {
			return err
		}
	}
	for key, rid := range have {
		if !want[key] {
			if err := q.DeleteFollowRecipient(ctx, queries.DeleteFollowRecipientParams{ID: rid, FollowID: id}); err != nil {
				return err
			}
		}
	}
	return nil
}

func jsonOrEmpty(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("[]")
	}
	return b
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// CreateFollow stores a follow owned by the caller. Without recipients it is
// a personal digest for the caller.
func (s *Service) CreateFollow(ctx context.Context, in FollowInput) (Follow, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return Follow{}, err
	}
	if err := s.deps.Checker.Require(ctx, authz.SchedulesManage); err != nil {
		return Follow{}, err
	}
	if len(in.Recipients) == 0 {
		self := sub.UserID
		in.Recipients = []RecipientInput{{Kind: RecipientUser, UserID: &self}}
	}
	next, err := s.validateFollow(ctx, &in, false)
	if err != nil {
		return Follow{}, err
	}
	id := uuid.Must(uuid.NewV7())
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.InsertFollow(ctx, queries.InsertFollowParams{
			ID: id, OwnerID: sub.UserID, Name: in.Name, Measure: in.Measure, TimeDimension: in.TimeDimension,
			Filters: in.Filters, Segments: jsonOrEmpty(nonNil(in.Segments)), Dimensions: jsonOrEmpty(nonNil(in.Dimensions)),
			Frequency: string(in.Frequency), Hour: int16(in.Hour), Timezone: in.Timezone, //nolint:gosec // validated to 0..23
			SendAsOwner: in.SendAsOwner, Enabled: in.Enabled, NextRunAt: tsOf(next),
		}); err != nil {
			return err
		}
		if err := s.writeFollowRecipients(ctx, q, id, in.Recipients); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "follow.create", "metric_follow", id, map[string]any{
			"measure": in.Measure, "frequency": string(in.Frequency), "recipients": len(in.Recipients), "send_as_owner": in.SendAsOwner,
		})
	})
	if err != nil {
		return Follow{}, err
	}
	return s.GetFollow(ctx, id)
}

// loadFollow returns the follow if the caller owns it or administers
// schedules; others get ErrNotFound.
func (s *Service) loadFollow(ctx context.Context, id uuid.UUID) (queries.MetricFollow, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return queries.MetricFollow{}, err
	}
	row, err := s.q.GetFollow(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, err
	}
	if row.OwnerID != sub.UserID && !s.isAdmin(ctx) {
		return queries.MetricFollow{}, ErrNotFound
	}
	return row, nil
}

func (s *Service) fillFollow(ctx context.Context, f *Follow) error {
	rows, err := s.q.ListFollowRecipients(ctx, f.ID)
	if err != nil {
		return err
	}
	f.Recipients = make([]FollowRecipient, len(rows))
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
		fr := FollowRecipient{Recipient: rc, Unsubscribed: r.UnsubscribedAt.Valid}
		if r.Frequency != nil {
			fr.Frequency = insight.Frequency(*r.Frequency)
		}
		f.Recipients[i] = fr
	}
	return nil
}

// GetFollow returns one follow.
func (s *Service) GetFollow(ctx context.Context, id uuid.UUID) (Follow, error) {
	row, err := s.loadFollow(ctx, id)
	if err != nil {
		return Follow{}, err
	}
	f := toFollow(row)
	return f, s.fillFollow(ctx, &f)
}

// ListFollows returns the caller's follows, or everyone's for an
// administrator who asks for all.
func (s *Service) ListFollows(ctx context.Context, all bool) ([]Follow, error) {
	sub, err := s.caller(ctx)
	if err != nil {
		return nil, err
	}
	var owner *uuid.UUID
	if !all || !s.isAdmin(ctx) {
		owner = &sub.UserID
	}
	rows, err := s.q.ListFollows(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]Follow, len(rows))
	for i, r := range rows {
		out[i] = toFollow(r)
		if err := s.fillFollow(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// UpdateFollow replaces the settings of a follow.
func (s *Service) UpdateFollow(ctx context.Context, id uuid.UUID, in FollowInput) (Follow, error) {
	cur, err := s.loadFollow(ctx, id)
	if err != nil {
		return Follow{}, err
	}
	if len(in.Recipients) == 0 {
		self := cur.OwnerID
		in.Recipients = []RecipientInput{{Kind: RecipientUser, UserID: &self}}
	}
	next, err := s.validateFollow(ctx, &in, cur.SendAsOwner)
	if err != nil {
		return Follow{}, err
	}
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.UpdateFollow(ctx, queries.UpdateFollowParams{
			ID: id, Name: in.Name, Measure: in.Measure, TimeDimension: in.TimeDimension, Filters: in.Filters,
			Segments: jsonOrEmpty(nonNil(in.Segments)), Dimensions: jsonOrEmpty(nonNil(in.Dimensions)),
			Frequency: string(in.Frequency), Hour: int16(in.Hour), Timezone: in.Timezone, //nolint:gosec // validated to 0..23
			SendAsOwner: in.SendAsOwner, Enabled: in.Enabled, NextRunAt: tsOf(next),
		}); err != nil {
			return err
		}
		if err := s.writeFollowRecipients(ctx, q, id, in.Recipients); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "follow.update", "metric_follow", id, map[string]any{
			"measure": in.Measure, "frequency": string(in.Frequency), "recipients": len(in.Recipients), "enabled": in.Enabled,
		})
	})
	if err != nil {
		return Follow{}, err
	}
	return s.GetFollow(ctx, id)
}

// DeleteFollow removes a follow, its recipients and delivery history.
func (s *Service) DeleteFollow(ctx context.Context, id uuid.UUID) error {
	if _, err := s.loadFollow(ctx, id); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		if _, err := s.q.WithTx(tx).DeleteFollow(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, s.actor(ctx), "follow.delete", "metric_follow", id, nil)
	})
}

// SendFollowNow queues a digest right away, for the period that ended last.
func (s *Service) SendFollowNow(ctx context.Context, id uuid.UUID) error {
	if _, err := s.loadFollow(ctx, id); err != nil {
		return err
	}
	if s.jobs == nil {
		return errors.New("schedule: job queue unavailable")
	}
	at := s.deps.Now().UTC().Truncate(time.Second)
	if _, err := s.jobs.Insert(ctx, FollowArgs{FollowID: id, ScheduledFor: at}, nil); err != nil {
		return err
	}
	return s.record(ctx, nil, s.actor(ctx), "follow.send", "metric_follow", id, map[string]any{"trigger": "manual"})
}

// Preferences is what a recipient sees behind the link in a digest.
type Preferences struct {
	Name         string
	Measure      string
	Frequency    insight.Frequency // effective
	Default      insight.Frequency // the follow's own
	Unsubscribed bool
	// Allowed lists the frequencies the recipient may choose.
	Allowed []insight.Frequency
}

// ErrBadToken means a preference token is unknown or does not match.
var ErrBadToken = errors.New("schedule: invalid preference token")

// recipientByToken authenticates a preference token. It reveals nothing but
// the same error for every failure.
func (s *Service) recipientByToken(ctx context.Context, token string) (queries.FollowRecipient, queries.MetricFollow, error) {
	idPart, _, ok := strings.Cut(token, ".")
	id, err := uuid.Parse(idPart)
	if !ok || err != nil || len(token) > 200 {
		return queries.FollowRecipient{}, queries.MetricFollow{}, ErrBadToken
	}
	r, err := s.q.GetFollowRecipient(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, queries.MetricFollow{}, ErrBadToken
	}
	if err != nil {
		return r, queries.MetricFollow{}, err
	}
	plain, err := s.deps.Crypto.Decrypt(ctx, r.Token, followTokenAAD(id))
	if err != nil || subtle.ConstantTimeCompare(plain, []byte(token)) != 1 {
		return r, queries.MetricFollow{}, ErrBadToken
	}
	f, err := s.q.GetFollow(ctx, r.FollowID)
	if err != nil {
		return r, f, ErrBadToken
	}
	return r, f, nil
}

func allowedFrequencies(follow insight.Frequency) []insight.Frequency {
	var out []insight.Frequency
	for _, f := range []insight.Frequency{insight.Daily, insight.Weekly, insight.Monthly} {
		if f.NoMoreOftenThan(follow) {
			out = append(out, f)
		}
	}
	return out
}

func preferencesOf(r queries.FollowRecipient, f queries.MetricFollow) Preferences {
	def := insight.Frequency(f.Frequency)
	p := Preferences{Name: f.Name, Measure: f.Measure, Frequency: def, Default: def, Unsubscribed: r.UnsubscribedAt.Valid, Allowed: allowedFrequencies(def)}
	if r.Frequency != nil && insight.Frequency(*r.Frequency).NoMoreOftenThan(def) {
		p.Frequency = insight.Frequency(*r.Frequency)
	}
	return p
}

// GetPreferences returns the choices behind a preference link. It needs no
// session: the token is the credential, and it grants nothing but these
// choices.
func (s *Service) GetPreferences(ctx context.Context, token string) (Preferences, error) {
	r, f, err := s.recipientByToken(ctx, token)
	if err != nil {
		return Preferences{}, err
	}
	return preferencesOf(r, f), nil
}

// PreferenceChange is a recipient's choice: unsubscribe, subscribe again or
// set a frequency. Exactly one of Unsubscribe, Resubscribe and a non-empty
// Frequency applies.
type PreferenceChange struct {
	Unsubscribe bool
	Resubscribe bool
	Frequency   insight.Frequency
}

// SetPreferences applies a recipient's choice and audits it.
func (s *Service) SetPreferences(ctx context.Context, token string, c PreferenceChange) (Preferences, error) {
	r, f, err := s.recipientByToken(ctx, token)
	if err != nil {
		return Preferences{}, err
	}
	freq, unsub := r.Frequency, r.UnsubscribedAt
	action := ""
	switch {
	case c.Unsubscribe:
		unsub, action = tsOf(ptr(s.deps.Now())), "unsubscribe"
	case c.Resubscribe:
		unsub, action = pgtype.Timestamptz{}, "resubscribe"
	case c.Frequency != "":
		if !c.Frequency.Valid() || !c.Frequency.NoMoreOftenThan(insight.Frequency(f.Frequency)) {
			return Preferences{}, fmt.Errorf("%w: a digest can be received no more often than it is sent (%s)", ErrInvalid, f.Frequency)
		}
		v := string(c.Frequency)
		freq, action = &v, "frequency"
	default:
		return Preferences{}, fmt.Errorf("%w: nothing to change", ErrInvalid)
	}
	err = pgx.BeginFunc(ctx, s.deps.DB, func(tx pgx.Tx) error {
		if err := s.q.WithTx(tx).SetFollowRecipientPreferences(ctx, queries.SetFollowRecipientPreferencesParams{ID: r.ID, Frequency: freq, UnsubscribedAt: unsub}); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.Actor{Type: audit.ActorAnonymous}, "follow.preferences", "metric_follow", f.ID, map[string]any{
			"recipient": r.ID.String(), "action": action,
		})
	})
	if err != nil {
		return Preferences{}, err
	}
	r.Frequency, r.UnsubscribedAt = freq, unsub
	return preferencesOf(r, f), nil
}

func ptr[T any](v T) *T { return &v }
