// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package bigquery

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	scope          = "https://www.googleapis.com/auth/bigquery"
	googleTokenURI = "https://oauth2.googleapis.com/token" // #nosec G101 -- public endpoint, not a credential
)

// serviceAccount is the part of a Google service account key file we use.
type serviceAccount struct {
	Type         string `json:"type"`
	ClientEmail  string `json:"client_email"`
	PrivateKey   string `json:"private_key"`
	PrivateKeyID string `json:"private_key_id"`
	TokenURI     string `json:"token_uri"`
}

// parseServiceAccount reads and validates a key file. The token endpoint
// must be Google's unless allowCustomToken is set (tests and emulators), so
// a crafted key file cannot make Kpivia send its signed assertion to
// another host.
func parseServiceAccount(raw string, allowCustomToken bool) (*serviceAccount, *rsa.PrivateKey, error) {
	var sa serviceAccount
	if err := json.Unmarshal([]byte(raw), &sa); err != nil {
		return nil, nil, errors.New("service account key is not valid JSON")
	}
	if sa.Type != "" && sa.Type != "service_account" {
		return nil, nil, fmt.Errorf("unsupported credential type %q; use a service account key", sa.Type)
	}
	if sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, nil, errors.New("service account key needs client_email and private_key")
	}
	if sa.TokenURI == "" {
		sa.TokenURI = googleTokenURI
	}
	if sa.TokenURI != googleTokenURI && !allowCustomToken {
		return nil, nil, errors.New("service account token_uri must be " + googleTokenURI)
	}
	block, _ := pem.Decode([]byte(sa.PrivateKey))
	if block == nil {
		return nil, nil, errors.New("service account private_key is not PEM encoded")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, nil, errors.New("service account private_key is not a valid PKCS#8 key")
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, nil, errors.New("service account private_key is not an RSA key")
	}
	return &sa, rk, nil
}

// tokenSource exchanges a signed assertion for an access token and caches
// it until shortly before it expires.
type tokenSource struct {
	sa   *serviceAccount
	key  *rsa.PrivateKey
	http *http.Client

	mu     sync.Mutex
	token  string
	expiry time.Time
}

func (s *tokenSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && time.Until(s.expiry) > 5*time.Minute {
		return s.token, nil
	}
	assertion, err := s.assertion(time.Now())
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.sa.TokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("bigquery: token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &tr)
	if resp.StatusCode != http.StatusOK || tr.AccessToken == "" {
		return "", fmt.Errorf("bigquery: sign-in failed (http %d): %s %s", resp.StatusCode, tr.Error, tr.Description)
	}
	s.token = tr.AccessToken
	s.expiry = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	return s.token, nil
}

func (s *tokenSource) assertion(now time.Time) (string, error) {
	enc := func(v any) (string, error) {
		b, err := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b), err
	}
	hdr := map[string]string{"alg": "RS256", "typ": "JWT"}
	if s.sa.PrivateKeyID != "" {
		hdr["kid"] = s.sa.PrivateKeyID
	}
	h, err := enc(hdr)
	if err != nil {
		return "", err
	}
	c, err := enc(map[string]any{
		"iss": s.sa.ClientEmail, "scope": scope, "aud": s.sa.TokenURI,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	signing := h + "." + c
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}
