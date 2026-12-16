// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package passwords_test

import (
	"context"
	"crypto/sha1" //nolint:gosec // test data in HIBP format
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
)

var fast = passwords.Params{Memory: 64, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}

func TestHashVerify(t *testing.T) {
	h := passwords.NewHasher(fast, 2)
	enc, err := h.Hash(t.Context(), "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Fatalf("encoding %q", enc)
	}
	if _, err := h.Verify(t.Context(), enc, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Verify(t.Context(), enc, "correct horse battery stapl"); !errors.Is(err, passwords.ErrMismatch) {
		t.Fatalf("wrong password: %v", err)
	}
	stronger := passwords.NewHasher(passwords.Params{Memory: 128, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}, 1)
	rehash, err := stronger.Verify(t.Context(), enc, "correct horse battery staple")
	if err != nil || !rehash {
		t.Fatalf("rehash = %v, %v", rehash, err)
	}
	for _, bad := range []string{"", "$argon2i$v=19$m=64,t=1,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA", "$argon2id$v=19$m=0,t=1,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA", "plain"} {
		if _, err := h.Verify(t.Context(), bad, "x"); err == nil || errors.Is(err, passwords.ErrMismatch) {
			t.Errorf("Verify(%q) = %v", bad, err)
		}
	}
	h.Burn(t.Context(), "anything")
}

func TestDefaultParamsHash(t *testing.T) {
	h := passwords.NewHasher(passwords.DefaultParams, 1)
	enc, err := h.Hash(t.Context(), "pw")
	if err != nil || !strings.Contains(enc, "m=19456,t=2,p=1") {
		t.Fatalf("%q %v", enc, err)
	}
}

func TestPolicy(t *testing.T) {
	p := passwords.Policy{MinLength: 12}
	tests := []struct {
		pw   string
		want passwords.Reason
	}{
		{"short", passwords.ReasonTooShort},
		{"ünïcødé-ok", passwords.ReasonTooShort}, // 10 runes
		{strings.Repeat("a", 300), passwords.ReasonTooLong},
		{"aaaaaaaaaaaaaa", passwords.ReasonCommon},
		{"abcdefghijklmn", passwords.ReasonCommon},
		{"PASSWORD1234", passwords.ReasonCommon},
		{"qwertyuiop123", passwords.ReasonCommon},
		{"ada.lovelace!1", passwords.ReasonContext},
		{"glacier-trumpet-velvet", ""},
		{"ada-glacier-trumpet-velvet", ""},
	}
	for _, tt := range tests {
		err := p.Check(t.Context(), tt.pw, "ada.lovelace@example.com", "Ada Lovelace")
		r, rejected := passwords.IsRejected(err)
		switch {
		case tt.want == "" && err != nil:
			t.Errorf("%q rejected: %v", tt.pw, err)
		case tt.want != "" && (!rejected || r.Reason != tt.want):
			t.Errorf("%q: got %v, want %s", tt.pw, err, tt.want)
		}
	}
}

func hibpHash(pw string) string {
	s := sha1.Sum([]byte(pw)) //nolint:gosec // test data
	return strings.ToUpper(hex.EncodeToString(s[:]))
}

func TestHIBP(t *testing.T) {
	var gotPath, gotPadding string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotPadding = r.URL.Path, r.Header.Get("Add-Padding")
		h := hibpHash("hunter2-but-longer")
		_, _ = fmt.Fprintf(w, "0000000000000000000000000000000000A:0\r\n%s:42\r\n", h[5:])
	}))
	defer srv.Close()
	c := passwords.HIBP{Client: srv.Client(), BaseURL: srv.URL + "/range/"}
	ok, err := c.Breached(t.Context(), "hunter2-but-longer")
	if err != nil || !ok {
		t.Fatalf("breached = %v %v", ok, err)
	}
	if gotPath != "/range/"+hibpHash("hunter2-but-longer")[:5] || gotPadding != "true" {
		t.Fatalf("request %q padding %q", gotPath, gotPadding)
	}
	if ok, _ := c.Breached(t.Context(), "something else entirely"); ok {
		t.Fatal("false positive")
	}

	p := passwords.Policy{MinLength: 8, Breach: c}
	if r, ok := passwords.IsRejected(p.Check(t.Context(), "hunter2-but-longer")); !ok || r.Reason != passwords.ReasonBreached {
		t.Fatal("policy did not reject breached password")
	}
	down := passwords.Policy{MinLength: 8, Breach: passwords.HIBP{BaseURL: "http://127.0.0.1:1/"}}
	err = down.Check(context.Background(), "glacier-trumpet-velvet")
	if _, rejected := passwords.IsRejected(err); err == nil || rejected {
		t.Fatalf("unreachable service: %v", err)
	}
}

func TestFile(t *testing.T) {
	var lines []string
	present := []string{}
	for i := range 2000 {
		pw := fmt.Sprintf("breached-%d", i)
		if i%3 == 0 {
			present = append(present, pw)
			lines = append(lines, hibpHash(pw)+fmt.Sprintf(":%d", i+1))
		}
	}
	sort.Strings(lines)
	for _, withCount := range []bool{true, false} {
		ls := lines
		if !withCount {
			ls = make([]string, len(lines))
			for i, l := range lines {
				ls[i], _, _ = strings.Cut(l, ":")
			}
		}
		path := filepath.Join(t.TempDir(), "pwned.txt")
		if err := os.WriteFile(path, []byte(strings.Join(ls, "\r\n")), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := passwords.OpenFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, pw := range present {
			if ok, err := f.Breached(t.Context(), pw); err != nil || !ok {
				t.Fatalf("%q not found (%v)", pw, err)
			}
		}
		for i := range 2000 {
			if i%3 == 0 {
				continue
			}
			if ok, _ := f.Breached(t.Context(), fmt.Sprintf("breached-%d", i)); ok {
				t.Fatalf("false positive %d", i)
			}
		}
		_ = f.Close()
	}
}
