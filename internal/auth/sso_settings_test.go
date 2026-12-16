// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import "testing"

func TestPasswordBlocked(t *testing.T) {
	off := SSOSettings{}
	on := SSOSettings{Enforce: true, BreakGlassEmails: []string{"root@example.com"}}
	for _, tc := range []struct {
		name          string
		set           SSOSettings
		email         string
		blocked, bglc bool
	}{
		{"not enforced", off, "a@example.com", false, false},
		{"enforced", on, "a@example.com", true, false},
		{"break-glass", on, "root@example.com", false, true},
		{"break-glass, other case and spaces", on, "  ROOT@Example.com ", false, true},
		{"invalid address is blocked", on, "root", true, false},
		{"empty", on, "", true, false},
		{"empty list", SSOSettings{Enforce: true}, "root@example.com", true, false},
	} {
		blocked, bg := passwordBlocked(tc.set, tc.email)
		if blocked != tc.blocked || bg != tc.bglc {
			t.Errorf("%s: blocked=%v breakGlass=%v", tc.name, blocked, bg)
		}
	}
}
