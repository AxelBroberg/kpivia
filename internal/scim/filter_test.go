// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"encoding/json"
	"testing"
)

func resource(t *testing.T, s string) map[string]any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return lowerKeys(v).(map[string]any)
}

func TestParseFilterMatch(t *testing.T) {
	user := resource(t, `{
		"id": "abc-123", "userName": "Ada@Example.com", "externalId": "Ext-1", "active": true,
		"name": {"givenName": "Ada", "familyName": "Lovelace"},
		"emails": [{"value": "ada@example.com", "type": "work", "primary": true}, {"value": "ada@home.example", "type": "home"}],
		"meta": {"lastModified": "2026-01-02T00:00:00Z"}
	}`)
	tests := []struct {
		filter string
		want   bool
	}{
		{`userName eq "ada@example.com"`, true}, // case-insensitive attribute value
		{`USERNAME EQ "ADA@EXAMPLE.COM"`, true}, // case-insensitive attribute and operator names
		{`externalId eq "Ext-1"`, true},
		{`externalId eq "ext-1"`, false}, // externalId is case-exact
		{`id eq "ABC-123"`, false},
		{`userName ne "ada@example.com"`, false},
		{`userName ne "bob@example.com"`, true},
		{`userName co "@example"`, true},
		{`userName sw "ada"`, true},
		{`userName ew ".com"`, true},
		{`userName pr`, true},
		{`title pr`, false},
		{`active eq true`, true},
		{`active eq false`, false},
		{`name.familyName eq "lovelace"`, true},
		{`emails.value eq "ada@home.example"`, true},
		{`emails[type eq "work" and primary eq true].value eq "x"`, false}, // sub-attribute after a value path is not a filter form
		{`emails[type eq "work" and value co "example.com"]`, true},
		{`emails[type eq "home" and value co "example.com"]`, false},
		{`userName eq "x" or externalId eq "Ext-1"`, true},
		{`userName eq "x" and externalId eq "Ext-1"`, false},
		{`not (userName eq "x")`, true},
		{`(userName eq "x" or active eq true) and not (title pr)`, true},
		{`userName eq "x" or userName eq "y" and active eq true`, false}, // and binds tighter than or
		{`meta.lastModified gt "2026-01-01T00:00:00Z"`, true},
	}
	for _, tc := range tests {
		f, err := ParseFilter(tc.filter)
		if tc.filter == `emails[type eq "work" and primary eq true].value eq "x"` {
			if err == nil {
				t.Errorf("%s: want a parse error", tc.filter)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.filter, err)
			continue
		}
		if got := f.Match(user); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.filter, got, tc.want)
		}
	}
}

func TestParseFilterErrors(t *testing.T) {
	for _, s := range []string{
		``, `userName`, `userName eq`, `userName eq "x`, `userName foo "x"`, `(userName eq "x"`, `userName eq "x")`,
		`userName eq x`, `userName eq "x" and`, `not userName eq "x"`, `emails[type eq "work"`, `userName eq "x" userName eq "y"`,
	} {
		if _, err := ParseFilter(s); err == nil {
			t.Errorf("%q: want an error", s)
		}
	}
	deep := ""
	for range 40 {
		deep += "("
	}
	deep += `userName eq "x"`
	for range 40 {
		deep += ")"
	}
	if _, err := ParseFilter(deep); err == nil {
		t.Error("deeply nested filter accepted")
	}
}

func TestSimpleEq(t *testing.T) {
	f, _ := ParseFilter(`userName eq "ada@example.com"`)
	if a, v, ok := simpleEq(f); !ok || a != "username" || v != "ada@example.com" {
		t.Fatalf("simpleEq = %q %q %v", a, v, ok)
	}
	for _, s := range []string{`userName co "a"`, `userName eq "a" and active eq true`, `name.givenName eq "a"`, `active eq true`} {
		f, _ := ParseFilter(s)
		if _, _, ok := simpleEq(f); ok {
			t.Errorf("%s answered by simpleEq", s)
		}
	}
}

func TestFilterEscapes(t *testing.T) {
	f, err := ParseFilter(`displayName eq "say \"hi\" \\ there"`)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Match(map[string]any{"displayname": `say "hi" \ there`}) {
		t.Error("escaped string did not match")
	}
}
