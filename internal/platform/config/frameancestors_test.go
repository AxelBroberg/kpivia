// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"slices"
	"testing"
)

func TestValidateFrameAncestor(t *testing.T) {
	good := []string{
		"https://contoso.sharepoint.com", "https://*.sharepoint.com", "https://teams.microsoft.com",
		"https://intranet.example.com:8443", "https://a-b.example.org",
	}
	bad := []string{
		"", "*", "https://*", "https://*.com", "*.sharepoint.com", "http://contoso.sharepoint.com",
		"https://", "https://contoso", "'self'", "'none'", "https:", "data:",
		"https://contoso.sharepoint.com/sites/x", "https://contoso.sharepoint.com?x=1",
		"https://user@contoso.sharepoint.com", "https://contoso.sharepoint.com;script-src *",
		"https://contoso.sharepoint.com *", "https://Contoso.sharepoint.com", "https://a.*.com",
		"https://contoso.sharepoint.com:0", "https://contoso.sharepoint.com:99999", "https://contoso.sharepoint.com:",
		"https://-x.example.com", "https://x..example.com",
	}
	for _, s := range good {
		if err := ValidateFrameAncestor(s); err != nil {
			t.Errorf("%q rejected: %v", s, err)
		}
	}
	for _, s := range bad {
		if err := ValidateFrameAncestor(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestExpandFrameAncestorPresets(t *testing.T) {
	got := ExpandFrameAncestorPresets([]string{"TEAMS", "https://contoso.sharepoint.com", "teams"})
	if len(got) != 5 || got[0] != "https://teams.microsoft.com" || got[4] != "https://contoso.sharepoint.com" {
		t.Errorf("got %v", got)
	}
	for _, v := range got {
		if err := ValidateFrameAncestor(v); err != nil {
			t.Errorf("preset value invalid: %v", err)
		}
	}
	for name, list := range frameAncestorPresets {
		for _, v := range list {
			if err := ValidateFrameAncestor(v); err != nil {
				t.Errorf("preset %s: %v", name, err)
			}
		}
	}
	if !slices.Equal(ExpandFrameAncestorPresets([]string{"https://x.example.com"}), []string{"https://x.example.com"}) {
		t.Error("origin changed")
	}
}

func TestCheckFrameAncestorsLimit(t *testing.T) {
	var many []string
	for i := 0; i < 51; i++ {
		many = append(many, "https://a.example.com")
	}
	if CheckFrameAncestors(many) == nil {
		t.Error("51 entries accepted")
	}
}

func TestLoadEmbedFrameAncestors(t *testing.T) {
	cfg, err := Load(env(map[string]string{"KPIVIA_EMBED_FRAME_ANCESTORS": "teams, https://contoso.sharepoint.com"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.HTTP.EmbedFrameAncestors; len(got) != 5 || got[4] != "https://contoso.sharepoint.com" {
		t.Errorf("ancestors = %v", got)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
	if _, err = Load(env(map[string]string{"KPIVIA_EMBED_FRAME_ANCESTORS": "*"})); err == nil {
		t.Error("wildcard accepted")
	}
}

func TestEmbedMicrosoftConfig(t *testing.T) {
	ok := map[string]string{
		"KPIVIA_EMBED_FRAME_ANCESTORS":     "teams",
		"KPIVIA_EMBED_MICROSOFT_AUDIENCES": "api://bi.example.com/abc, abc",
	}
	cfg, err := Load(env(ok))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Embed.MicrosoftAudiences) != 2 || cfg.Embed.MicrosoftScope != "access_as_user" {
		t.Errorf("embed = %+v", cfg.Embed)
	}
	for name, vars := range map[string]map[string]string{
		"audience without hosts": {"KPIVIA_EMBED_MICROSOFT_AUDIENCES": "abc"},
		"blank in audience":      {"KPIVIA_EMBED_FRAME_ANCESTORS": "teams", "KPIVIA_EMBED_MICROSOFT_AUDIENCES": "a b"},
		"bad scope":              {"KPIVIA_EMBED_FRAME_ANCESTORS": "teams", "KPIVIA_EMBED_MICROSOFT_SCOPE": "a b"},
	} {
		if _, err := Load(env(vars)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
