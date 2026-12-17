// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

const (
	// maxAuthFailures is the number of rejected bearer tokens one client
	// address may present within authFailureWindow before further requests
	// are refused with 429 until the window ends.
	defaultMaxAuthFailures = 10
	authFailureWindow      = 5 * time.Minute
	// maxThrottleEntries bounds memory: when exceeded, expired entries are
	// dropped, and if none are, the table is reset.
	maxThrottleEntries = 10000
)

// failureThrottle counts failed SCIM authentications per client address. The
// token has high entropy, so this is defence in depth and keeps failures from
// flooding logs, consistent with the limits on sign-in and embed exchange.
type failureThrottle struct {
	mu      sync.Mutex
	limit   int
	now     func() time.Time
	entries map[string]*failureEntry
}

type failureEntry struct {
	count int
	start time.Time
}

func newFailureThrottle() *failureThrottle {
	return &failureThrottle{limit: defaultMaxAuthFailures, now: time.Now, entries: map[string]*failureEntry{}}
}

// blocked reports whether ip is over the limit, and how long until it may
// try again.
func (t *failureThrottle) blocked(ip string) (bool, time.Duration) {
	if t == nil {
		return false, 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entries[ip]
	if e == nil {
		return false, 0
	}
	now := t.now()
	if now.Sub(e.start) >= authFailureWindow {
		delete(t.entries, ip)
		return false, 0
	}
	if e.count >= t.limit {
		return true, e.start.Add(authFailureWindow).Sub(now)
	}
	return false, 0
}

// fail records a rejected token and reports whether it tripped the limit.
func (t *failureThrottle) fail(ip string) (tripped bool) {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	e := t.entries[ip]
	if e == nil || now.Sub(e.start) >= authFailureWindow {
		if len(t.entries) >= maxThrottleEntries {
			for k, v := range t.entries {
				if now.Sub(v.start) >= authFailureWindow {
					delete(t.entries, k)
				}
			}
			if len(t.entries) >= maxThrottleEntries {
				clear(t.entries)
			}
		}
		e = &failureEntry{start: now}
		t.entries[ip] = e
	}
	e.count++
	return e.count == t.limit
}

// succeed forgets earlier failures of ip.
func (t *failureThrottle) succeed(ip string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.entries, ip)
}

// auditThrottled records that a client address was blocked for presenting
// too many invalid tokens. It never fails the request.
func (s *Service) auditThrottled(ctx context.Context) {
	if s == nil || s.d.Audit == nil || s.d.DB == nil {
		return
	}
	err := pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		return s.d.Audit.RecordTx(ctx, tx, audit.Event{
			Actor: audit.Actor{Type: audit.ActorAnonymous}, Action: "scim.auth.throttled",
			Target: audit.Target{Type: "scim", ID: "token"}, Outcome: audit.Denied,
			Details: map[string]any{"failures": s.throttle.limit, "window_seconds": int(authFailureWindow.Seconds())},
		})
	})
	if err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "record scim throttle audit event", slog.Any("error", err))
	}
}

// SetAuthFailureLimit changes how many rejected tokens one client address may
// present per window before it is blocked. It exists for tests that probe
// authentication with many wrong tokens from one address; n < 1 is ignored.
func (s *Service) SetAuthFailureLimit(n int) {
	if s == nil || s.throttle == nil || n < 1 {
		return
	}
	s.throttle.mu.Lock()
	s.throttle.limit = n
	s.throttle.mu.Unlock()
}
