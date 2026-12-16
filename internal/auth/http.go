// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
)

// CSRFHeader carries the session's CSRF token on unsafe requests.
const CSRFHeader = "X-CSRF-Token"

// Cookies configures the session cookie.
type Cookies struct {
	// Secure sends the cookie only over HTTPS and uses the __Host- prefix,
	// which also pins it to this host and path "/". Only local plain-HTTP
	// development turns it off.
	Secure bool
}

// Name returns the session cookie name.
func (c Cookies) Name() string {
	if c.Secure {
		return "__Host-kpivia_session"
	}
	return "kpivia_session"
}

// relax clears Secure on a cookie for local plain-HTTP development
// (KPIVIA_AUTH_COOKIE_SECURE=false). Cookies are Secure everywhere else.
func (c Cookies) relax(ck *http.Cookie) { //nolint:gosec // Secure is cleared only for the explicit local plain-HTTP development opt-out
	if !c.Secure {
		ck.Secure = false
	}
}

func (c Cookies) cookie(value string, expires time.Time) *http.Cookie {
	ck := &http.Cookie{
		Name:     c.Name(),
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		// Lax: the cookie accompanies top-level navigation from other sites
		// (links in emails), never cross-site subresource or POST requests.
		SameSite: http.SameSiteLaxMode,
	}
	c.relax(ck)
	if value == "" {
		ck.MaxAge = -1
	} else {
		ck.Expires = expires
	}
	return ck
}

// cookieSink collects Set-Cookie headers from handlers that do not see the
// ResponseWriter (the generated strict API handlers).
type cookieSink struct {
	cookies []*http.Cookie
}

type sinkKey struct{}

// SetSessionCookie asks Middleware to set the session cookie on the
// response of the current request.
func SetSessionCookie(ctx context.Context, c Cookies, s *NewSession) {
	if sink, ok := ctx.Value(sinkKey{}).(*cookieSink); ok {
		sink.cookies = append(sink.cookies, c.cookie(s.Token, s.ExpiresAt))
	}
}

// SSOCookieName returns the name of the cookie that binds a pending single
// sign-on to the browser that started it (same rules as the session cookie).
func (c Cookies) SSOCookieName() string {
	if c.Secure {
		return "__Host-kpivia_sso"
	}
	return "kpivia_sso"
}

// SetSSOCookie asks Middleware to set the single sign-on state cookie, or
// to delete it when value is empty. It lives for ttl, is HttpOnly and
// SameSite=Lax (it must accompany the identity provider's redirect back,
// a top-level cross-site navigation) and is never readable by scripts.
func SetSSOCookie(ctx context.Context, c Cookies, value string, ttl time.Duration) {
	sink, ok := ctx.Value(sinkKey{}).(*cookieSink)
	if !ok {
		return
	}
	ck := &http.Cookie{
		Name: c.SSOCookieName(), Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	c.relax(ck)
	if value == "" {
		ck.MaxAge = -1
	} else {
		ck.MaxAge = int(ttl.Seconds())
	}
	sink.cookies = append(sink.cookies, ck)
}

// SAMLCookieName returns the name of the cookie that binds a pending SAML
// sign-on to the browser that started it.
func (c Cookies) SAMLCookieName() string {
	if c.Secure {
		return "__Host-kpivia_saml"
	}
	return "kpivia_saml"
}

// SetSAMLCookie asks Middleware to set the SAML state cookie, or to delete
// it when value is empty. The identity provider returns the browser with a
// cross-site POST, on which browsers withhold SameSite=Lax cookies, so the
// cookie is SameSite=None (which requires Secure). Without Secure (local
// plain-HTTP development only) no SameSite attribute is set, and browsers
// apply their own default. It is HttpOnly, short-lived and holds only the
// random state that is single use server-side.
func SetSAMLCookie(ctx context.Context, c Cookies, value string, ttl time.Duration) {
	sink, ok := ctx.Value(sinkKey{}).(*cookieSink)
	if !ok {
		return
	}
	ck := &http.Cookie{ //nolint:gosec // SameSite is set below (None over HTTPS; browser default in plain-HTTP development)
		Name: c.SAMLCookieName(), Value: value, Path: "/", HttpOnly: true, Secure: true,
	}
	c.relax(ck)
	if c.Secure {
		ck.SameSite = http.SameSiteNoneMode
	}
	if value == "" {
		ck.MaxAge = -1
	} else {
		ck.MaxAge = int(ttl.Seconds())
	}
	sink.cookies = append(sink.cookies, ck)
}

// RequestFromContext returns the HTTP request that Middleware is serving.
func RequestFromContext(ctx context.Context) (*http.Request, bool) {
	r, ok := ctx.Value(requestKey{}).(*http.Request)
	return r, ok
}

type requestKey struct{}

// ClearSessionCookie asks Middleware to delete the session cookie.
func ClearSessionCookie(ctx context.Context, c Cookies) {
	if sink, ok := ctx.Value(sinkKey{}).(*cookieSink); ok {
		sink.cookies = append(sink.cookies, c.cookie("", time.Time{}))
	}
}

type sinkWriter struct {
	http.ResponseWriter
	sink    *cookieSink
	flushed bool
}

func (w *sinkWriter) flush() {
	if w.flushed {
		return
	}
	w.flushed = true
	for _, c := range w.sink.cookies {
		http.SetCookie(w.ResponseWriter, c)
	}
	if len(w.sink.cookies) > 0 {
		w.Header().Set("Cache-Control", "no-store")
	}
}

func (w *sinkWriter) WriteHeader(code int) { w.flush(); w.ResponseWriter.WriteHeader(code) }
func (w *sinkWriter) Write(b []byte) (int, error) {
	w.flush()
	return w.ResponseWriter.Write(b)
}
func (w *sinkWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Middleware authenticates requests that carry a session cookie and
// enforces CSRF protection for them:
//
//   - a valid session puts a *Principal in the context (CurrentUser);
//   - an invalid or expired session cookie is cleared, and the request
//     continues unauthenticated;
//   - unsafe methods (anything but GET, HEAD, OPTIONS) with a valid session
//     must send the session's CSRF token in X-CSRF-Token, else 403.
//
// Requests with "Authorization: Bearer kpv_…" authenticate with an API
// token instead: an invalid token is a 401 (never a fallback to the
// cookie), and no CSRF token is needed because browsers do not attach
// bearer tokens on their own.
func Middleware(svc *Service, c Cookies) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sink := &cookieSink{}
			sw := &sinkWriter{ResponseWriter: w, sink: sink}
			ctx := context.WithValue(r.Context(), sinkKey{}, sink)
			ctx = context.WithValue(ctx, requestKey{}, r)

			// The SAML ACS is posted by the identity provider from another
			// site and needs no session: whatever session cookie the browser
			// holds is neither read nor subject to the CSRF check, and the
			// handler signs the person in afresh.
			skip := r.Method == http.MethodPost && (r.URL.Path == SAMLACSPath || r.URL.Path == EmbedExchangePath)
			if _, already := PrincipalFrom(ctx); !already && !skip {
				if secret, ok := bearerToken(r); ok {
					p, err := svc.AuthenticateToken(ctx, secret)
					switch {
					case err == nil:
						ctx = WithPrincipal(ctx, p)
						ctx = logging.NewContext(ctx, logging.FromContext(ctx).With("user_id", p.User.ID.String(), "token_id", p.TokenID.String()))
					case errors.Is(err, ErrUnauthenticated):
						sw.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
						problem.Error(sw, r, http.StatusUnauthorized, "The API token is invalid, expired or revoked.")
						return
					default:
						logging.FromContext(ctx).ErrorContext(ctx, "token lookup failed", "error", err)
						problem.Error(sw, r, http.StatusServiceUnavailable, "")
						return
					}
				} else if ck, err := r.Cookie(c.Name()); err == nil && ck.Value != "" {
					p, err := svc.Authenticate(ctx, ck.Value)
					switch {
					case err == nil:
						if !safeMethod(r.Method) && !validCSRF(r.Header.Get(CSRFHeader), p.CSRFToken) {
							problem.Error(sw, r, http.StatusForbidden, "Missing or invalid CSRF token. Reload the page and try again.")
							return
						}
						ctx = WithPrincipal(ctx, p)
						ctx = logging.NewContext(ctx, logging.FromContext(ctx).With("user_id", p.User.ID.String()))
					case errors.Is(err, ErrUnauthenticated):
						ClearSessionCookie(ctx, c)
					default:
						logging.FromContext(ctx).ErrorContext(ctx, "session lookup failed", "error", err)
						problem.Error(sw, r, http.StatusServiceUnavailable, "")
						return
					}
				}
			}
			next.ServeHTTP(sw, r.WithContext(ctx))
			sw.flush()
		})
	}
}

// bearerToken returns the API token of an "Authorization: Bearer" header.
func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func validCSRF(got, want string) bool {
	return got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
