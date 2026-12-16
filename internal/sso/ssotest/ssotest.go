// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package ssotest is a small in-process OpenID Connect provider for tests:
// discovery, key set, authorisation and token endpoints on an httptest
// server, with ID tokens signed by a fresh RSA key. It auto-approves every
// authorisation request for the person configured in User, and can misbehave
// in the ways the verification must catch.
package ssotest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// User is who signs in at the provider.
type User struct {
	Subject string
	Email   string
	// Unverified makes the provider assert email_verified=false.
	Unverified bool
	Name       string
	Groups     []string
	AMR        []string
	// Extra claims are added as they are (after the standard ones).
	Extra map[string]any
}

// Fault is a way for the provider to send a bad token.
type Fault string

// Faults.
const (
	NoFault        Fault = ""
	WrongNonce     Fault = "nonce"
	WrongAudience  Fault = "audience"
	WrongIssuer    Fault = "issuer"
	Expired        Fault = "expired"
	WrongSignature Fault = "signature"
	NoIDToken      Fault = "no_id_token"
)

// Provider is the fake identity provider.
type Provider struct {
	// URL is the issuer.
	URL      string
	ClientID string
	Secret   string

	mu    sync.Mutex
	user  User
	fault Fault
	codes map[string]pending
	srv   *httptest.Server
	key   *rsa.PrivateKey
	other *rsa.PrivateKey
	// Requests counts calls to the token endpoint.
	tokenCalls int
	// redirects are the registered redirect URIs, as at a real provider.
	redirects map[string]bool
}

type pending struct {
	nonce, challenge, redirect string
	user                       User
	fault                      Fault
}

// New starts a provider that stops with the test.
func New(t testing.TB) *Provider { return newAt(t, "") }

// NewEntra starts a provider whose issuer has the shape of a Microsoft Entra
// ID v2.0 tenant issuer, <host>/<tenant>/v2.0, for tests of the embedding
// token exchange.
func NewEntra(t testing.TB, tenant string) *Provider { return newAt(t, "/"+tenant+"/v2.0") }

// SignClaims returns a JWT with exactly these claims, signed with the
// provider's key (or, with WrongSignature, with a key it does not publish).
func (p *Provider) SignClaims(claims map[string]any, f Fault) string {
	key := p.key
	if f == WrongSignature {
		key = p.other
	}
	return sign(key, claims)
}

func newAt(t testing.TB, prefix string) *Provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{ClientID: "kpivia-test", Secret: rand.Text(), codes: map[string]pending{}, redirects: map[string]bool{}, key: key, other: other}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+prefix+"/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET "+prefix+"/jwks", p.jwks)
	mux.HandleFunc("GET "+prefix+"/authorize", p.authorize)
	mux.HandleFunc("POST "+prefix+"/token", p.token)
	p.srv = httptest.NewServer(mux)
	p.URL = p.srv.URL + prefix
	t.Cleanup(p.srv.Close)
	return p
}

// RegisterRedirect registers a redirect URI the provider may send users back
// to; authorisation requests for any other URI are refused.
func (p *Provider) RegisterRedirect(uri string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.redirects[uri] = true
}

// SetUser sets who signs in next.
func (p *Provider) SetUser(u User) {
	p.mu.Lock()
	p.user = u
	p.mu.Unlock()
}

// SetFault makes the provider misbehave for authorisations from now on.
func (p *Provider) SetFault(f Fault) {
	p.mu.Lock()
	p.fault = f
	p.mu.Unlock()
}

// TokenCalls returns how many times the token endpoint was called.
func (p *Provider) TokenCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tokenCalls
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{
		"issuer":                                p.URL,
		"authorization_endpoint":                p.URL + "/authorize",
		"token_endpoint":                        p.URL + "/token",
		"jwks_uri":                              p.URL + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "k1",
		"n": b64(p.key.N.Bytes()), "e": b64(big.NewInt(int64(p.key.E)).Bytes()),
	}}})
}

// authorize approves every request and redirects back with a code.
func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != p.ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("redirect_uri") == "" {
		http.Error(w, "bad authorisation request", http.StatusBadRequest)
		return
	}
	redirect := ""
	p.mu.Lock()
	for registered := range p.redirects {
		if registered == q.Get("redirect_uri") {
			redirect = registered
		}
	}
	p.mu.Unlock()
	if redirect == "" {
		http.Error(w, "unregistered redirect_uri", http.StatusBadRequest)
		return
	}
	u, err := url.Parse(redirect)
	if err != nil {
		http.Error(w, "bad redirect", http.StatusBadRequest)
		return
	}
	code := randomString()
	p.mu.Lock()
	p.codes[code] = pending{nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), redirect: redirect, user: p.user, fault: p.fault}
	p.mu.Unlock()
	v := u.Query()
	v.Set("code", code)
	v.Set("state", q.Get("state"))
	u.RawQuery = v.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.tokenCalls++
	p.mu.Unlock()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != p.ClientID || secret != p.Secret {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]string{"error": "invalid_client"})
		return
	}
	p.mu.Lock()
	c, ok := p.codes[r.PostForm.Get("code")]
	delete(p.codes, r.PostForm.Get("code")) // single use
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if r.PostForm.Get("grant_type") != "authorization_code" || !ok || r.PostForm.Get("redirect_uri") != c.redirect ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": "invalid_grant"})
		return
	}
	resp := map[string]any{"access_token": randomString(), "token_type": "Bearer", "expires_in": 300}
	if c.fault != NoIDToken {
		resp["id_token"] = p.idToken(c)
	}
	writeJSON(w, resp)
}

func (p *Provider) idToken(c pending) string {
	now := time.Now()
	u := c.user
	claims := map[string]any{
		"iss": p.URL, "aud": p.ClientID, "sub": u.Subject, "nonce": c.nonce,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"email": u.Email, "email_verified": !u.Unverified, "name": u.Name,
	}
	if u.Groups != nil {
		claims["groups"] = u.Groups
	}
	if u.AMR != nil {
		claims["amr"] = u.AMR
	}
	for k, v := range u.Extra {
		claims[k] = v
	}
	key := p.key
	switch c.fault {
	case WrongNonce:
		claims["nonce"] = "not-the-nonce"
	case WrongAudience:
		claims["aud"] = "another-client"
	case WrongIssuer:
		claims["iss"] = "https://evil.example.com"
	case Expired:
		claims["iat"], claims["exp"] = now.Add(-2*time.Hour).Unix(), now.Add(-time.Hour).Unix()
	case WrongSignature:
		key = p.other
	}
	return sign(key, claims)
}

func sign(key *rsa.PrivateKey, claims map[string]any) string {
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	body, _ := json.Marshal(claims)
	in := b64(hdr) + "." + b64(body)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return in + "." + b64(sig)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func randomString() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return b64(b)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
