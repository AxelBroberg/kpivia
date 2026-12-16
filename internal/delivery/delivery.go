// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package delivery

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
)

// Kind is a delivery channel type.
type Kind string

// Channel kinds.
const (
	KindEmail   Kind = "email"
	KindSlack   Kind = "slack"
	KindTeams   Kind = "teams"
	KindWebhook Kind = "webhook"
)

// Valid reports whether k is a known kind.
func (k Kind) Valid() bool {
	switch k {
	case KindEmail, KindSlack, KindTeams, KindWebhook:
		return true
	}
	return false
}

// ErrUnavailable means the channel kind is not configured on this server (for
// example email without KPIVIA_SMTP_HOST).
var ErrUnavailable = errors.New("delivery: channel not configured")

// Attachment is a file sent with a message.
type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
}

// Message is what is delivered.
type Message struct {
	// ID is unique per delivery attempt group; webhook receivers can use it
	// to de-duplicate retries.
	ID string
	// Event names what happened, for example "report.delivered" or
	// "alert.firing".
	Event   string
	Subject string
	Text    string
	// Link points to the item in Kpivia; empty when KPIVIA_PUBLIC_URL is
	// unset.
	Link string
	// Attachments are sent by email and webhook. Slack and Teams only get
	// text and the link.
	Attachments []Attachment
}

// Target is one destination.
type Target struct {
	Kind Kind
	// Address is the email address (KindEmail).
	Address string
	// URL is the https endpoint (Slack, Teams, webhook).
	URL string
	// Secret signs webhook requests (KindWebhook); optional but advised.
	Secret string
}

// Validate checks a target without contacting it.
func (t Target) Validate() error {
	switch t.Kind {
	case KindEmail:
		if strings.ContainsAny(t.Address, "\r\n") {
			return fmt.Errorf("%w: invalid email address", ErrInvalidTarget)
		}
		a, err := mail.ParseAddress(t.Address)
		if err != nil || a.Address != t.Address {
			return fmt.Errorf("%w: invalid email address", ErrInvalidTarget)
		}
	case KindSlack, KindTeams, KindWebhook:
		if _, err := ValidateURL(t.URL); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: unknown channel kind %q", ErrInvalidTarget, t.Kind)
	}
	return nil
}

// Delivery sends a message to a target.
type Delivery interface {
	Deliver(ctx context.Context, t Target, m Message) error
}

// Router implements Delivery over the configured channels.
type Router struct {
	// Mail sends email; nil leaves email unavailable.
	Mail   kmail.Sender
	Egress *Egress
	// Now is replaceable in tests.
	Now func() time.Time

	client *http.Client
}

// NewRouter returns a Router. mailer may be nil.
func NewRouter(mailer kmail.Sender, egress *Egress) *Router {
	if egress == nil {
		egress = &Egress{}
	}
	return &Router{Mail: mailer, Egress: egress, Now: time.Now, client: egress.HTTPClient(15 * time.Second)}
}

// EmailEnabled reports whether email can be delivered.
func (r *Router) EmailEnabled() bool { return r.Mail != nil }

// Deliver implements Delivery.
func (r *Router) Deliver(ctx context.Context, t Target, m Message) error {
	if err := t.Validate(); err != nil {
		return err
	}
	switch t.Kind {
	case KindEmail:
		if r.Mail == nil {
			return fmt.Errorf("%w: email", ErrUnavailable)
		}
		text := m.Text
		if m.Link != "" {
			text += "\n\n" + m.Link
		}
		att := make([]kmail.Attachment, len(m.Attachments))
		for i, a := range m.Attachments {
			att[i] = kmail.Attachment{Name: a.Name, ContentType: a.ContentType, Data: a.Data}
		}
		return r.Mail.Send(ctx, kmail.Message{To: t.Address, Subject: m.Subject, Text: text, Attachments: att})
	case KindSlack:
		text := "*" + escapeSlack(m.Subject) + "*\n" + escapeSlack(m.Text)
		if m.Link != "" {
			text += "\n<" + m.Link + "|Open in Kpivia>"
		}
		return r.post(ctx, t.URL, mustJSON(map[string]any{"text": text}), "")
	case KindTeams:
		body := m.Text
		if m.Link != "" {
			body += "\n\n[Open in Kpivia](" + m.Link + ")"
		}
		return r.post(ctx, t.URL, mustJSON(teamsCard(m.Subject, body)), "")
	case KindWebhook:
		return r.post(ctx, t.URL, webhookBody(m), t.Secret)
	}
	return fmt.Errorf("%w: %q", ErrInvalidTarget, t.Kind)
}

func escapeSlack(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// teamsCard is an Adaptive Card message, accepted by Teams workflow webhooks.
func teamsCard(title, body string) map[string]any {
	return map[string]any{
		"type": "message",
		"attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive",
			"content": map[string]any{
				"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
				"type":    "AdaptiveCard",
				"version": "1.4",
				"body": []any{
					map[string]any{"type": "TextBlock", "text": title, "weight": "Bolder", "size": "Medium", "wrap": true},
					map[string]any{"type": "TextBlock", "text": body, "wrap": true},
				},
			},
		}},
	}
}

func webhookBody(m Message) []byte {
	type att struct {
		Name        string `json:"name"`
		ContentType string `json:"contentType"`
		Data        []byte `json:"data"` // base64 in JSON
	}
	atts := make([]att, len(m.Attachments))
	for i, a := range m.Attachments {
		atts[i] = att(a)
	}
	return mustJSON(map[string]any{
		"id": m.ID, "event": m.Event, "subject": m.Subject, "text": m.Text, "link": m.Link, "attachments": atts,
	})
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only maps of strings and slices
	}
	return b
}

// Sign returns the X-Kpivia-Signature value for body at time ts.
func Sign(secret string, ts time.Time, body []byte) string {
	t := strconv.FormatInt(ts.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(t + "."))
	mac.Write(body)
	return "t=" + t + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// PermanentError marks a failure that retrying will not fix (a 4xx response
// other than 408 and 429, or a denied destination).
type PermanentError struct{ Err error }

func (e *PermanentError) Error() string { return e.Err.Error() }
func (e *PermanentError) Unwrap() error { return e.Err }

func (r *Router) post(ctx context.Context, rawURL string, body []byte, secret string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidTarget, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Kpivia")
	if secret != "" {
		req.Header.Set("X-Kpivia-Signature", Sign(secret, r.Now(), body))
	}
	resp, err := r.client.Do(req)
	if err != nil {
		// The URL can carry a token (Slack); never echo it.
		var ue interface{ Unwrap() error }
		if errors.As(err, &ue) && ue.Unwrap() != nil {
			err = ue.Unwrap()
		}
		if errors.Is(err, ErrEgressDenied) {
			return &PermanentError{err}
		}
		return fmt.Errorf("delivery: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	err = fmt.Errorf("delivery: endpoint answered HTTP %d", resp.StatusCode)
	if resp.StatusCode >= 300 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
		return &PermanentError{err}
	}
	return err
}
