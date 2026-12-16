// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := newLimiter(60, 3, func() time.Time { return now })
	for i := range 3 {
		if ok, _ := l.allow("k"); !ok {
			t.Fatalf("attempt %d limited", i)
		}
	}
	ok, wait := l.allow("k")
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("4th attempt: %v %v", ok, wait)
	}
	if ok, _ := l.allow("other"); !ok {
		t.Fatal("keys are not independent")
	}
	now = now.Add(time.Second)
	if ok, _ := l.allow("k"); !ok {
		t.Fatal("token not refilled")
	}
}

func TestTokens(t *testing.T) {
	a, ha := newToken()
	b, _ := newToken()
	if a == b || len(a) != 43 || len(ha) != 32 || string(hashToken(a)) != string(ha) {
		t.Fatalf("tokens %q %q", a, b)
	}
	if csrfToken(a) == csrfToken(b) || csrfToken(a) == a {
		t.Fatal("bad CSRF derivation")
	}
}

func TestNormaliseEmail(t *testing.T) {
	for in, want := range map[string]string{" Ada@Example.COM ": "ada@example.com", "a@b.c": "a@b.c"} {
		if got, err := NormaliseEmail(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "ada", "Ada <ada@example.com>", "a@b.c\r\nBcc: x@y.z", strings256()} {
		if _, err := NormaliseEmail(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func strings256() string {
	b := make([]byte, 250)
	for i := range b {
		b[i] = 'a'
	}
	return string(b) + "@b.cd"
}

func TestEscapeLike(t *testing.T) {
	if got, want := EscapeLike(`50%_off\`), `50\%\_off\\`; got != want {
		t.Fatalf("EscapeLike = %q, want %q", got, want)
	}
}
