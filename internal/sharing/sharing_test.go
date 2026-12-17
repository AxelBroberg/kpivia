// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sharing

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestUnlockTokens(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	id := uuid.New()
	now := time.Now()
	tok := sign(key, id, now.Add(time.Hour))

	if !verify(key, id, tok, now) {
		t.Fatal("a fresh token was refused")
	}
	if verify(key, id, tok, now.Add(2*time.Hour)) {
		t.Fatal("an expired token was accepted")
	}
	if verify(key, uuid.New(), tok, now) {
		t.Fatal("a token of another link was accepted")
	}
	if verify([]byte("another key another key another!"), id, tok, now) {
		t.Fatal("a token signed with another key was accepted")
	}
	// Extending the expiry invalidates the signature.
	_, sig, _ := cut(tok)
	if verify(key, id, "99999999999."+sig, now) {
		t.Fatal("a token with a changed expiry was accepted")
	}
	for _, bad := range []string{"", ".", "x.y", "123", tok + "x"} {
		if verify(key, id, bad, now) {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

func cut(s string) (string, string, bool) {
	for i := range s {
		if s[i] == '.' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func TestPasswordLockout(t *testing.T) {
	s := New(Deps{Config: Config{Enabled: true}})
	id := uuid.New()
	now := time.Now()
	for i := 0; i < maxFailures; i++ {
		if s.locked(id, now) {
			t.Fatalf("locked after %d failures", i)
		}
		s.fail(id, now)
	}
	if !s.locked(id, now) {
		t.Fatal("not locked after the limit")
	}
	if s.locked(uuid.New(), now) {
		t.Fatal("another link was locked")
	}
	if s.locked(id, now.Add(failureWindow+time.Second)) {
		t.Fatal("still locked after the window")
	}
}

func TestResolveRefusesWhenDisabledOrMalformed(t *testing.T) {
	s := New(Deps{Config: Config{Enabled: false}})
	if _, err := s.Resolve(t.Context(), Prefix+"abc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("disabled: %v", err)
	}
	on := New(Deps{Config: Config{Enabled: true}})
	for _, bad := range []string{"", "abc", Prefix + string(make([]byte, 200))} {
		if _, err := on.Resolve(t.Context(), bad); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}
