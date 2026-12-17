// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFailureThrottle(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	th := newFailureThrottle()
	th.now = func() time.Time { return now }
	for i := 1; i <= defaultMaxAuthFailures; i++ {
		if b, _ := th.blocked("1.2.3.4"); b {
			t.Fatalf("blocked after %d failures", i-1)
		}
		if th.fail("1.2.3.4") != (i == defaultMaxAuthFailures) {
			t.Fatalf("tripped wrong at %d", i)
		}
	}
	if b, wait := th.blocked("1.2.3.4"); !b || wait <= 0 {
		t.Fatalf("not blocked: %v %v", b, wait)
	}
	if b, _ := th.blocked("5.6.7.8"); b {
		t.Fatal("other address blocked")
	}
	now = now.Add(authFailureWindow)
	if b, _ := th.blocked("1.2.3.4"); b {
		t.Fatal("still blocked after window")
	}
	th.fail("9.9.9.9")
	th.succeed("9.9.9.9")
	if th.entries["9.9.9.9"] != nil {
		t.Fatal("success did not reset")
	}
}

func TestBlockedClientGets429(t *testing.T) {
	t.Parallel()
	svc := &Service{throttle: newFailureThrottle()}
	for range defaultMaxAuthFailures {
		svc.throttle.fail("")
	}
	h := NewHandler(svc)
	req := httptest.NewRequest(http.MethodGet, "/scim/v2/Users", nil)
	req.Header.Set("Authorization", "Bearer "+TokenPrefix+"anything")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}
