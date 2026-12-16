// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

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
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// SignatureHeader carries the webhook signature:
// "t=<unix seconds>,v1=<hex HMAC-SHA256(secret, t + "." + body)>".
// Receivers recompute it, compare in constant time and reject old
// timestamps to stop replays.
const SignatureHeader = "Kpivia-Signature"

// MinWebhookSecretLen is the shortest accepted signing secret.
const MinWebhookSecretLen = 32

// WebhookSink posts batches as JSON ({"events": [...]}) to an HTTPS URL.
type WebhookSink struct {
	url    string
	secret []byte
	client *http.Client
	now    func() time.Time
}

// NewWebhookSink validates the URL (HTTPS, or HTTP to a loopback address
// for local collectors) and returns the sink. Redirects are not followed.
func NewWebhookSink(rawURL, secret string) (*WebhookSink, error) {
	if err := ValidateWebhookURL(rawURL); err != nil {
		return nil, err
	}
	if len(secret) < MinWebhookSecretLen {
		return nil, fmt.Errorf("webhook secret must be at least %d characters", MinWebhookSecretLen)
	}
	return &WebhookSink{
		url:    rawURL,
		secret: []byte(secret),
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: time.Now,
	}, nil
}

// ValidateWebhookURL accepts https URLs, and http URLs whose host is a
// loopback address. It never echoes the URL, which may embed credentials.
func ValidateWebhookURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return errors.New("webhook URL is not an absolute URL")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if ip := net.ParseIP(host); (ip != nil && ip.IsLoopback()) || host == "localhost" {
			return nil
		}
		return errors.New("webhook URL must use https (http is allowed only for loopback addresses)")
	default:
		return errors.New("webhook URL must use https")
	}
}

// Name implements Sink.
func (*WebhookSink) Name() string { return "webhook" }

// Sign returns the SignatureHeader value for body at time t.
func Sign(secret, body []byte, t time.Time) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// Send implements Sink. Any 2xx response accepts the batch.
func (s *WebhookSink) Send(ctx context.Context, events []Exported) error {
	body, err := json.Marshal(struct {
		Events []Exported `json:"events"`
	}{events})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("webhook: invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "kpivia-audit-export")
	req.Header.Set(SignatureHeader, Sign(s.secret, body, s.now()))
	resp, err := s.client.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err // the URL may embed credentials
		}
		return fmt.Errorf("webhook: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webhook: HTTP %d", resp.StatusCode)
	}
	return nil
}

// Close implements Sink.
func (s *WebhookSink) Close() error {
	s.client.CloseIdleConnections()
	return nil
}
