// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// tokenCache caches a bearer token until shortly before it expires.
type tokenCache struct {
	mu      sync.Mutex
	token   string
	expires time.Time
	fetch   func(ctx context.Context) (token string, ttl time.Duration, err error)
}

func (c *tokenCache) get(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires.Add(-time.Minute)) {
		return c.token, nil
	}
	tok, ttl, err := c.fetch(ctx)
	if err != nil {
		return "", err
	}
	c.token, c.expires = tok, time.Now().Add(ttl)
	return tok, nil
}

type tokenReply struct {
	AccessToken string      `json:"access_token"`
	ExpiresIn   json.Number `json:"expires_in"`
}

func (r tokenReply) result() (string, time.Duration, error) {
	secs, err := r.ExpiresIn.Int64()
	if r.AccessToken == "" || err != nil || secs <= 0 {
		return "", 0, errors.New("token service returned an unexpected reply")
	}
	return r.AccessToken, time.Duration(secs) * time.Second, nil
}

// postToken requests a token with a form body (OAuth 2.0 client credentials
// and JWT bearer grants).
func postToken(ctx context.Context, tokenURL string, form url.Values, hdr map[string]string) (string, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	return doToken(req)
}

// getToken requests a token from an instance metadata service.
func getToken(ctx context.Context, tokenURL string, hdr map[string]string) (string, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
	if err != nil {
		return "", 0, err
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	return doToken(req)
}

func doToken(req *http.Request) (string, time.Duration, error) {
	resp, err := httpClient.Do(req) //nolint:gosec // operator-configured identity endpoint
	if err != nil {
		return "", 0, fmt.Errorf("token request to %s: %w", req.URL.Host, errors.Unwrap(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", 0, &StatusError{Host: req.URL.Host, Status: resp.StatusCode}
	}
	var r tokenReply
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&r); err != nil {
		return "", 0, errors.New("token service returned an unexpected reply")
	}
	return r.result()
}
