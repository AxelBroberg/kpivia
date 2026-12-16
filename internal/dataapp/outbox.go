// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dataapp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/dataapp/queries"
	"github.com/AxelBroberg/kpivia/internal/delivery"
)

func newID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		panic(err) // only fails when the system has no random source
	}
	return id
}

type outboxPayload struct {
	Event   string `json:"event"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	Link    string `json:"link"`
}

// enqueue writes the webhook deliveries of an action in the action's own
// transaction, so a recorded action is never lost and an undone one never
// fires. Payloads carry ids and the action, never row values or comments.
func (s *Service) enqueue(ctx context.Context, q *queries.Queries, def definition, hooks []string, appID uuid.UUID, r Request, ev queries.AppRequestEvent, action string) error {
	for _, id := range hooks {
		for _, h := range def.Webhooks {
			if h.ID != id {
				continue
			}
			p, err := json.Marshal(outboxPayload{
				Event:   "app.request." + action,
				Subject: "Kpivia data app: " + action,
				Text:    "Request " + r.ID.String() + " of app " + appID.String() + ": " + action + " (state " + r.State + ").",
				Link:    s.link(appID),
			})
			if err != nil {
				return err
			}
			if err := q.InsertOutbox(ctx, queries.InsertOutboxParams{
				ID: newID(), RequestID: r.ID, EventSeq: ev.Seq, WebhookID: h.ID, Url: h.URL,
				Event: "app.request." + action, Payload: p,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) link(appID uuid.UUID) string {
	if s.d.PublicURL == "" {
		return ""
	}
	return s.d.PublicURL + "/apps/" + appID.String()
}

// backoff is the wait before attempt n+1.
func backoff(attempts int) time.Duration {
	d := time.Minute << min(attempts, 8) // 1m, 2m ... about 4h
	return min(d, 6*time.Hour)
}

// DeliverDue sends the webhooks that are due and returns how many it tried.
// The delivery router enforces the egress policy: https only, private and
// metadata addresses refused, no redirects (ADR-0024).
func (s *Service) DeliverDue(ctx context.Context, batch int) (int, error) {
	if s.d.Delivery == nil {
		return 0, nil
	}
	var rows []queries.ClaimOutboxRow
	if err := pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		var err error
		rows, err = s.q.WithTx(tx).ClaimOutbox(ctx, int32(batch)) //nolint:gosec // small constant
		if err != nil {
			return err
		}
		q := s.q.WithTx(tx)
		for _, o := range rows {
			var p outboxPayload
			_ = json.Unmarshal(o.Payload, &p)
			target := delivery.Target{Kind: delivery.KindWebhook, URL: o.Url}
			var derr error
			if len(o.SigningSecret) > 0 {
				// A signed webhook is never sent unsigned.
				var plain []byte
				if s.d.Crypto == nil {
					derr = errors.New("signing secret unavailable")
				} else if plain, derr = s.d.Crypto.Decrypt(ctx, o.SigningSecret, secretAAD(o.AppID, o.WebhookID)); derr != nil {
					derr = errors.New("signing secret unavailable")
				}
				target.Secret = string(plain)
			}
			if derr == nil {
				derr = s.d.Delivery.Deliver(ctx, target, delivery.Message{
					ID: o.ID.String(), Event: p.Event, Subject: p.Subject, Text: p.Text, Link: p.Link,
				})
			}
			var perm *delivery.PermanentError
			var merr error
			switch {
			case derr == nil:
				merr = q.MarkOutboxSent(ctx, o.ID)
			case errors.As(derr, &perm) || errors.Is(derr, delivery.ErrInvalidTarget) || errors.Is(derr, delivery.ErrEgressDenied) || int(o.Attempts)+1 >= MaxAttempts:
				merr = q.MarkOutboxFailed(ctx, queries.MarkOutboxFailedParams{ID: o.ID, LastError: truncate(derr.Error())})
			default:
				merr = q.MarkOutboxRetry(ctx, queries.MarkOutboxRetryParams{
					ID: o.ID, NextAt: s.d.Now().Add(backoff(int(o.Attempts))), LastError: truncate(derr.Error()),
				})
			}
			if merr != nil {
				return merr
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// truncate keeps an error short; the URL is never part of it (the router
// strips it), so no secret is stored.
func truncate(s string) string {
	if len(s) > 300 {
		return s[:300]
	}
	return s
}

// Run delivers webhooks until ctx ends and purges old finished ones daily.
func (s *Service) Run(ctx context.Context) error {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	purge := time.NewTicker(24 * time.Hour)
	defer purge.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if n, err := s.DeliverDue(ctx, 20); err != nil && ctx.Err() == nil {
				slog.Default().Warn("dataapp: delivering webhooks failed", "error", err)
			} else if n > 0 {
				slog.Default().Debug("dataapp: webhooks tried", "count", n)
			}
		case <-purge.C:
			if _, err := s.q.PurgeOutbox(ctx, s.d.Now().AddDate(0, 0, -30)); err != nil && ctx.Err() == nil {
				slog.Default().Warn("dataapp: purging webhook deliveries failed", "error", err)
			}
			if _, err := s.PurgeOrphanSecrets(ctx); err != nil && ctx.Err() == nil {
				slog.Default().Warn("dataapp: purging webhook secrets failed", "error", err)
			}
		}
	}
}
