// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

// Owned is an alert or subscription with its owner, for lineage.
type Owned struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Name       string
	TargetKind string
	TargetID   uuid.UUID
}

// ListAllOwned returns every alert and every subscription of every owner,
// without checking access. It serves work done for the instance (telling
// owners that a change affects them); do not show its result to a user as it
// is.
func (s *Service) ListAllOwned(ctx context.Context) (alerts, subscriptions []Owned, err error) {
	as, err := s.q.ListAlerts(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	for _, a := range as {
		alerts = append(alerts, Owned{ID: a.ID, OwnerID: a.OwnerID, Name: a.Name, TargetKind: a.TargetKind, TargetID: a.TargetID})
	}
	ss, err := s.q.ListSubscriptions(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	for _, x := range ss {
		subscriptions = append(subscriptions, Owned{ID: x.ID, OwnerID: x.OwnerID, Name: x.Name, TargetKind: x.TargetKind, TargetID: x.TargetID})
	}
	return alerts, subscriptions, nil
}

// UserNames returns the display names of the given users, by ID. Unknown and
// inactive users are left out.
func (s *Service) UserNames(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string, len(ids))
	if s.deps.Directory == nil {
		return out
	}
	for _, id := range ids {
		if u, err := s.deps.Directory.User(ctx, id); err == nil && u.Active {
			out[id] = u.Name
		}
	}
	return out
}

// Notice is a message to owners about a change that affects their content.
type Notice struct {
	// Event is the delivery event name, for example "model.changed".
	Event   string
	Subject string
	// Text returns the message body for one user.
	Text func(user uuid.UUID) string
	// Link points at something in Kpivia; paths are joined to the public URL.
	Link string
	// Target is the audited object, for example the model.
	TargetType, TargetID string
}

// NotifyUsers emails each user a message, best effort: it needs email to be
// configured, skips users without an active account and logs failures without
// the address. It returns the number sent and records one audit event with
// the counts only, never addresses.
func (s *Service) NotifyUsers(ctx context.Context, users []uuid.UUID, n Notice) int {
	if !s.deps.EmailEnabled || s.deps.Directory == nil || s.deps.Delivery == nil {
		return 0
	}
	link := ""
	if s.deps.PublicURL != "" {
		link = strings.TrimRight(s.deps.PublicURL, "/") + n.Link
	}
	sent := 0
	for _, id := range users {
		u, err := s.deps.Directory.User(ctx, id)
		if err != nil || !u.Active || u.Email == "" {
			continue
		}
		msg := delivery.Message{
			ID: fmt.Sprintf("%s:%s:%s", n.Event, n.TargetID, id), Event: n.Event,
			Subject: n.Subject, Text: n.Text(id), Link: link,
		}
		if err := s.deps.Delivery.Deliver(ctx, delivery.Target{Kind: delivery.KindEmail, Address: u.Email}, msg); err != nil {
			logging.FromContext(ctx).WarnContext(ctx, "owner notice failed", "event", n.Event, "user_id", id.String())
			continue
		}
		sent++
	}
	_ = s.deps.Audit.Record(ctx, audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: "lineage.owners_notified",
		Target:  audit.Target{Type: n.TargetType, ID: n.TargetID},
		Outcome: audit.Success,
		Details: map[string]any{"event": n.Event, "owners": len(users), "sent": sent},
	})
	return sent
}
