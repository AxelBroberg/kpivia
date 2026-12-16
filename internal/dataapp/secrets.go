// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package dataapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/dataapp/queries"
)

// ErrUnavailable means webhook signing needs the encryption keys.
var ErrUnavailable = errors.New("webhook signing needs the encryption keys (KPIVIA_ENCRYPTION_KEYS)")

// secretAAD binds a sealed secret to its app and webhook, so a ciphertext
// cannot be moved to another webhook.
func secretAAD(app uuid.UUID, webhook string) []byte {
	return []byte("app-webhook-secret:" + app.String() + ":" + webhook)
}

// WebhookInfo describes a webhook of an app for its managers.
type WebhookInfo struct {
	ID     string
	Name   string
	Signed bool
}

type hookDef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// manage loads an app's webhooks for a caller who manages the app.
func (s *Service) manage(ctx context.Context, appID uuid.UUID) (authz.Subject, []hookDef, error) {
	sub, err := s.subject(ctx)
	if err != nil {
		return authz.Subject{}, nil, err
	}
	if err := s.d.Apps.RequireItem(ctx, authz.LevelManage, content.KindApp, appID); errors.Is(err, content.ErrNotFound) {
		return authz.Subject{}, nil, ErrNotFound
	} else if err != nil {
		return authz.Subject{}, nil, err
	}
	item, err := s.d.Apps.GetItem(ctx, content.KindApp, appID)
	if err != nil {
		return authz.Subject{}, nil, ErrNotFound
	}
	var def struct {
		Webhooks []hookDef `json:"webhooks"`
	}
	if err := json.Unmarshal(item.Definition, &def); err != nil {
		return authz.Subject{}, nil, err
	}
	return sub, def.Webhooks, nil
}

// Webhooks lists the webhooks of an app and whether each is signed. Needs
// manage on the app.
func (s *Service) Webhooks(ctx context.Context, appID uuid.UUID) ([]WebhookInfo, error) {
	_, hooks, err := s.manage(ctx, appID)
	if err != nil {
		return nil, err
	}
	signed, err := s.q.ListWebhookSecretIDs(ctx, appID)
	if err != nil {
		return nil, err
	}
	out := make([]WebhookInfo, len(hooks))
	for i, h := range hooks {
		out[i] = WebhookInfo{ID: h.ID, Name: h.Name, Signed: slices.Contains(signed, h.ID)}
	}
	return out, nil
}

// RotateWebhookSecret creates a new signing secret for a webhook, replacing
// any earlier one, and returns it. This is the only time it is visible: it is
// stored encrypted and never returned again. Receivers verify the
// X-Kpivia-Signature header with it. Needs manage on the app.
func (s *Service) RotateWebhookSecret(ctx context.Context, appID uuid.UUID, webhookID string) (string, error) {
	if s.d.Crypto == nil {
		return "", ErrUnavailable
	}
	sub, hooks, err := s.manage(ctx, appID)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(hooks, func(h hookDef) bool { return h.ID == webhookID }) {
		return "", ErrNotFound
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("dataapp: secret: %w", err)
	}
	secret := "whsec_" + hex.EncodeToString(raw)
	sealed, err := s.d.Crypto.Encrypt(ctx, []byte(secret), secretAAD(appID, webhookID))
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		if err := s.q.WithTx(tx).SetWebhookSecret(ctx, queries.SetWebhookSecretParams{
			ID: newID(), AppID: appID, WebhookID: webhookID, Secret: sealed, CreatedBy: &sub.UserID,
		}); err != nil {
			return err
		}
		return s.record(ctx, tx, sub, "app.webhook.secret.set", appID, audit.Success, map[string]any{"webhook": webhookID})
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

// ClearWebhookSecret stops signing a webhook. Needs manage on the app.
func (s *Service) ClearWebhookSecret(ctx context.Context, appID uuid.UUID, webhookID string) error {
	sub, _, err := s.manage(ctx, appID)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).DeleteWebhookSecret(ctx, queries.DeleteWebhookSecretParams{AppID: appID, WebhookID: webhookID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.record(ctx, tx, sub, "app.webhook.secret.clear", appID, audit.Success, map[string]any{"webhook": webhookID})
	})
}

// PurgeOrphanSecrets deletes the signing secrets of apps that were deleted
// and returns how many it removed. Run daily; a deleted app's secrets are
// useless meanwhile, because no webhook of that app fires any more.
func (s *Service) PurgeOrphanSecrets(ctx context.Context) (int64, error) {
	n, err := s.q.PurgeOrphanSecrets(ctx)
	if err != nil || n == 0 {
		return n, err
	}
	err = s.d.Audit.Record(ctx, audit.Event{
		Actor: audit.Actor{Type: audit.ActorSystem}, Action: "app.webhook.secret.purge",
		Target: audit.Target{Type: "app"}, Outcome: audit.Success, Details: map[string]any{"secrets": n},
	})
	return n, err
}
