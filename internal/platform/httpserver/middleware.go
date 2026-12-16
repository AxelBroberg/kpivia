// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package httpserver

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
)

// Middleware wraps an http.Handler.
type Middleware func(http.Handler) http.Handler

// Chain applies middlewares to h so that the first middleware is the
// outermost: Chain(h, a, b) handles a request as a(b(h)).
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// RequestID assigns a request ID to every request. A valid incoming
// X-Request-ID header (for example from a reverse proxy) is reused; otherwise
// a random ID is generated. The ID is echoed in the response header, stored in
// the request context (requestid.FromContext) and attached to the request
// logger (logging.FromContext) derived from base.
func RequestID(base *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get(requestid.Header)
			if !requestid.Valid(id) {
				id = requestid.New()
			}
			w.Header().Set(requestid.Header, id)
			ctx := requestid.NewContext(r.Context(), id)
			ctx = logging.NewContext(ctx, base.With(slog.String("request_id", logSafe(id))))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Recover turns panics in downstream handlers into a 500 problem response
// and logs the panic with its stack trace. http.ErrAbortHandler is re-panicked
// so that net/http can abort the connection as intended.
func Recover() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				p := recover()
				if p == nil {
					return
				}
				if p == http.ErrAbortHandler { //nolint:errorlint // sentinel compared by identity, as net/http does
					panic(p)
				}
				logging.FromContext(r.Context()).ErrorContext(r.Context(), "panic serving request",
					slog.String("panic", fmt.Sprint(p)),
					slog.String("stack", string(debug.Stack())),
				)
				// If the handler already started writing, this cannot change
				// the status; net/http logs the superfluous WriteHeader.
				problem.Error(w, r, http.StatusInternalServerError, "")
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaderOptions configures SecurityHeaders.
type SecurityHeaderOptions struct {
	// HSTS adds Strict-Transport-Security. Enable it only when clients reach
	// the server over HTTPS (in-process TLS, or a TLS-terminating proxy).
	HSTS bool
	// EmbedFrameAncestors are the origins allowed to frame the embed routes
	// (EmbedPathPrefix). Empty keeps them unframeable too. They are
	// validated by config.ValidateFrameAncestor; no other route is affected.
	EmbedFrameAncestors []string
}

// EmbedPathPrefix is the only route tree that may be framed by other sites
// (ADR-0022). The API and every other page keep frame-ancestors 'none'.
const EmbedPathPrefix = "/embed"

// isEmbedPath reports whether the path is /embed or below it. It compares
// the path as the router sees it, so "/embedded" and "/embed/../x" (cleaned
// by the mux before routing) are not embed routes.
func isEmbedPath(p string) bool {
	return p == EmbedPathPrefix || strings.HasPrefix(p, EmbedPathPrefix+"/")
}

// embedCSP is ContentSecurityPolicy with frame-ancestors set to the
// allow-list. Everything else stays as strict as the global policy.
func embedCSP(ancestors []string) string {
	return strings.Replace(ContentSecurityPolicy, "frame-ancestors 'none'",
		"frame-ancestors "+strings.Join(ancestors, " "), 1)
}

// ContentSecurityPolicy is the policy sent with every response. It allows
// only same-origin scripts, styles, fonts, images and connections, forbids
// plugins, framing and base-URI changes. Data URIs are allowed for images
// only (inline SVG icons and chart exports).
//
// Embedding gets a per-route frame-ancestors allow-list on /embed only
// (SecurityHeaderOptions.EmbedFrameAncestors); do not relax this global policy
// for it.
const ContentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self'; " +
	"img-src 'self' data:; " +
	"font-src 'self'; " +
	"connect-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// SecurityHeaders sets defensive response headers on every response.
func SecurityHeaders(opts SecurityHeaderOptions) Middleware {
	embedPolicy := ""
	if len(opts.EmbedFrameAncestors) > 0 {
		embedPolicy = embedCSP(opts.EmbedFrameAncestors)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			if embedPolicy != "" && isEmbedPath(r.URL.Path) {
				// X-Frame-Options cannot express an allow-list and its
				// ALLOW-FROM form is obsolete, so it is left out here;
				// frame-ancestors is supported by every current browser.
				h.Set("Content-Security-Policy", embedPolicy)
			} else {
				h.Set("Content-Security-Policy", ContentSecurityPolicy)
				h.Set("X-Frame-Options", "DENY")
			}
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
			if opts.HSTS || r.TLS != nil {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// AccessLog logs one record per request after it completes. It must run
// inside RequestID so that records carry the request ID.
func AccessLog() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			status := sw.status
			if status == 0 {
				status = http.StatusOK
			}
			level := slog.LevelInfo
			if status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			// Log the path only: query strings can carry filter values that
			// are personal data.
			logging.FromContext(r.Context()).LogAttrs(r.Context(), level, "http request",
				slog.String("method", logSafe(r.Method)),
				slog.String("path", logSafe(r.URL.Path)),
				slog.Int("status", status),
				slog.Int64("bytes", sw.bytes),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}

// statusWriter records the status code and body size of a response.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer (Flush,
// deadlines), which streaming endpoints rely on.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// logSafe removes line breaks from a request-controlled value so that it
// cannot forge log lines (CWE-117).
func logSafe(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	return strings.ReplaceAll(s, "\r", "")
}
