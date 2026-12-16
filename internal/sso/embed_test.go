// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"encoding/base64"
	"testing"
)

func TestTenantOfIssuer(t *testing.T) {
	const tid = "0b5a6b0c-3d9e-4b8e-9a39-1f4b6b8f2a11"
	good := map[string]string{
		"https://login.microsoftonline.com/" + tid + "/v2.0": tid,
		"https://login.microsoftonline.us/" + tid + "/v2.0/": tid,
		"http://127.0.0.1:5000/" + tid + "/v2.0":             tid,
	}
	for iss, want := range good {
		if got := tenantOfIssuer(iss); got != want {
			t.Errorf("%s: %q", iss, got)
		}
	}
	for _, iss := range []string{
		"", "https://sts.windows.net/" + tid + "/", "https://login.microsoftonline.com/common/v2.0",
		"https://login.microsoftonline.com/organizations/v2.0", "https://login.microsoftonline.com/" + tid,
		"https://login.microsoftonline.com/" + tid + "/v1.0", "https://example.com/a/b/" + tid + "/v2.0", "%zz",
	} {
		if got := tenantOfIssuer(iss); got != "" {
			t.Errorf("%q accepted: %q", iss, got)
		}
	}
}

func TestUnverifiedIssuer(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	if iss, ok := unverifiedIssuer("e30." + enc(`{"iss":"https://x.example/t/v2.0"}`) + ".sig"); !ok || iss != "https://x.example/t/v2.0" {
		t.Errorf("got %q %v", iss, ok)
	}
	for _, raw := range []string{"", "a.b", "a.b.c.d", "e30.!!!.sig", "e30." + enc(`{}`) + ".s", "e30." + enc(`{"iss":5}`) + ".s", "e30." + enc(`[`) + ".s"} {
		if _, ok := unverifiedIssuer(raw); ok {
			t.Errorf("%q accepted", raw)
		}
	}
}

func TestHasGroups(t *testing.T) {
	if !hasGroups(map[string]any{"groups": []any{"a"}}, "groups") {
		t.Error("groups present")
	}
	if hasGroups(map[string]any{}, "groups") {
		t.Error("no groups claim must not count")
	}
	if hasGroups(map[string]any{"groups": []any{"a"}, "_claim_names": map[string]any{"groups": "src1"}}, "groups") {
		t.Error("overage must not count")
	}
}

func TestEmbedScopesAreReadOnly(t *testing.T) {
	for _, s := range EmbedScopes() {
		switch s {
		case "content.read", "query.builder", "query.sql":
		default:
			t.Errorf("unexpected embed scope %q", s)
		}
	}
}
