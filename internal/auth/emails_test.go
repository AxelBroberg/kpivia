// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPickLanguage(t *testing.T) {
	cases := []struct{ saved, accept, def, want string }{
		{"sv", "de", "fr", "sv"},                      // saved choice wins
		{"nl-BE", "", "", "nl"},                       // regional variants use the parent text
		{"", "xx, de-AT;q=0.9, en;q=0.5", "fr", "de"}, // first supported Accept-Language tag
		{"", "*;q=0.1", "fr", "fr"},                   // wildcard is ignored: instance default
		{"", "", "", "en"},                            // English last
		{"", "zz", "zz", "en"},
	}
	for _, c := range cases {
		if got := pickLanguage(c.saved, c.accept, c.def); got != c.want {
			t.Errorf("pickLanguage(%q, %q, %q) = %q, want %q", c.saved, c.accept, c.def, got, c.want)
		}
	}
}

func TestEmailsAreLocalised(t *testing.T) {
	s := &Service{cfg: DefaultConfig()}
	s.cfg.InviteTTL, s.cfg.ResetTTL = 72*time.Hour, time.Hour
	for _, lang := range emailLanguages {
		inv := s.inviteMessage("a@example.com", "Ada", "https://x/y", lang)
		rst := s.resetMessage("a@example.com", "Ada", "https://x/z", lang, "")
		for _, m := range []string{inv.Subject, inv.Text, rst.Subject, rst.Text} {
			if strings.Contains(m, "%!") || strings.Contains(m, "%[") {
				t.Errorf("%s: bad format in %q", lang, m)
			}
		}
		if !strings.Contains(inv.Text, "https://x/y") || !strings.Contains(rst.Text, "https://x/z") {
			t.Errorf("%s: link missing", lang)
		}
	}
	sv := s.inviteMessage("a@example.com", "Ada", "l", "sv")
	if !strings.Contains(sv.Text, "Hej Ada") || !strings.Contains(sv.Text, "3 dagar") {
		t.Errorf("swedish invite = %q", sv.Text)
	}
	if en := s.inviteMessage("a@example.com", "Ada", "l", ""); !strings.Contains(en.Text, "3 days") {
		t.Errorf("english invite = %q", en.Text)
	}
	if de := s.resetMessage("a@example.com", "Ada", "l", "", "de-DE,de;q=0.9"); !strings.Contains(de.Subject, "zurücksetzen") {
		t.Errorf("german reset subject = %q", de.Subject)
	}
}
