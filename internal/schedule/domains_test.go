// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import "testing"

func TestDomainAllowed(t *testing.T) {
	open := &Service{}
	if !open.domainAllowed("a@anything.com") {
		t.Fatal("empty list must allow any domain")
	}
	s := &Service{deps: Deps{AllowedEmailDomains: []string{"example.com"}}}
	for addr, want := range map[string]bool{
		"a@example.com": true, "a@EXAMPLE.com": true, "a@evil.com": false,
		"a@sub.example.com": false, "a@example.com.evil.com": false, "nodomain": false,
	} {
		if got := s.domainAllowed(addr); got != want {
			t.Errorf("%s: got %v want %v", addr, got, want)
		}
	}
}
