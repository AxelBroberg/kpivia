// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"encoding/json"
	"slices"
	"testing"
)

func patchOps(t *testing.T, body string) []patchOp {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	ops, err := parsePatch(lowerKeys(v).(map[string]any))
	if err != nil {
		t.Fatalf("parsePatch: %v", err)
	}
	return ops
}

func TestUserPatchActiveForms(t *testing.T) {
	for name, body := range map[string]string{
		"entra boolean":      `{"Operations":[{"op":"Replace","path":"active","value":false}]}`,
		"entra string False": `{"Operations":[{"op":"Replace","path":"active","value":"False"}]}`,
		"lower string":       `{"Operations":[{"op":"replace","path":"active","value":"false"}]}`,
		"pathless object":    `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"Replace","value":{"active":false}}]}`,
		"pathless string":    `{"Operations":[{"op":"replace","value":{"Active":"False"}}]}`,
		"add":                `{"Operations":[{"op":"add","path":"active","value":false}]}`,
		"upper op name":      `{"Operations":[{"op":"REPLACE","path":"ACTIVE","value":false}]}`,
		"schema urn path":    `{"Operations":[{"op":"replace","path":"urn:ietf:params:scim:schemas:core:2.0:User:active","value":false}]}`,
	} {
		var c userChange
		if err := c.applyOps(patchOps(t, body)); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if c.active == nil || *c.active {
			t.Errorf("%s: active = %v, want false", name, c.active)
		}
	}
	for _, v := range []string{`"True"`, `true`, `"true"`} {
		var c userChange
		if err := c.applyOps(patchOps(t, `{"Operations":[{"op":"Replace","path":"active","value":`+v+`}]}`)); err != nil || c.active == nil || !*c.active {
			t.Errorf("value %s: active = %v, err %v", v, c.active, err)
		}
	}
	var c userChange
	err := c.applyOps(patchOps(t, `{"Operations":[{"op":"Replace","path":"active","value":"maybe"}]}`))
	if pe, ok := asPatchError(err); !ok || pe.scimType != "invalidValue" {
		t.Errorf("bad boolean: %v", err)
	}
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestUserPatchAttributes(t *testing.T) {
	var c userChange
	err := c.applyOps(patchOps(t, `{"Operations":[
		{"op":"Replace","path":"userName","value":"New@Example.com"},
		{"op":"Add","path":"displayName","value":"New Name"},
		{"op":"Replace","path":"externalId","value":"ext-9"},
		{"op":"Replace","path":"name.givenName","value":"New"},
		{"op":"Replace","path":"name.familyName","value":"Name"},
		{"op":"Replace","path":"emails[type eq \"work\"].value","value":"work@example.com"},
		{"op":"Replace","path":"phoneNumbers[type eq \"work\"].value","value":"123"},
		{"op":"Replace","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:manager","value":"someone"},
		{"op":"Replace","path":"title","value":"Boss"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		str(c.userName): "New@Example.com", str(c.displayName): "New Name", str(c.externalID): "ext-9",
		str(c.given): "New", str(c.family): "Name", str(c.email): "work@example.com",
	} {
		if k != want {
			t.Errorf("got %q, want %q", k, want)
		}
	}
	if n, ok := c.displayNameOf(); !ok || n != "New Name" {
		t.Errorf("display name = %q", n)
	}
}

func TestUserPatchPathlessObject(t *testing.T) {
	var c userChange
	err := c.applyOps(patchOps(t, `{"Operations":[{"op":"Replace","value":{
		"displayName":"Ada L","name.givenName":"Ada","name":{"familyName":"Lovelace"},
		"emails":[{"value":"home@example.com","type":"home"},{"value":"ada@example.com","type":"work"}],
		"externalId":"x1","active":"True"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if str(c.displayName) != "Ada L" || str(c.given) != "Ada" || str(c.family) != "Lovelace" || str(c.email) != "ada@example.com" || str(c.externalID) != "x1" || c.active == nil || !*c.active {
		t.Errorf("change = %+v", c)
	}
}

func TestUserPatchDisplayNameFromParts(t *testing.T) {
	var c userChange
	_ = c.applyOps(patchOps(t, `{"Operations":[{"op":"replace","path":"name.givenName","value":"Ada"},{"op":"replace","path":"name.familyName","value":"Lovelace"}]}`))
	if n, ok := c.displayNameOf(); !ok || n != "Ada Lovelace" {
		t.Errorf("display name = %q %v", n, ok)
	}
	var d userChange
	_ = d.applyOps(patchOps(t, `{"Operations":[{"op":"replace","path":"name.givenName","value":"Ada"}]}`))
	if _, ok := d.displayNameOf(); ok {
		t.Error("a lone given name must not rename the person")
	}
}

func TestUserPatchRemove(t *testing.T) {
	var c userChange
	if err := c.applyOps(patchOps(t, `{"Operations":[{"op":"remove","path":"externalId"},{"op":"remove","path":"displayName"},{"op":"remove","path":"title"}]}`)); err != nil {
		t.Fatal(err)
	}
	if c.externalID == nil || *c.externalID != "" || c.displayName != nil {
		t.Errorf("change = %+v", c)
	}
	if err := (&userChange{}).applyOps(patchOps(t, `{"Operations":[{"op":"remove"}]}`)); err == nil {
		t.Error("remove without a path accepted")
	}
	err := (&userChange{}).applyOps(patchOps(t, `{"Operations":[{"op":"remove","path":"active"}]}`))
	if pe, ok := asPatchError(err); !ok || pe.scimType != "invalidValue" {
		t.Errorf("removing active: %v", err)
	}
}

func TestParsePatchErrors(t *testing.T) {
	for name, body := range map[string]map[string]any{
		"no operations": {},
		"empty":         {"operations": []any{}},
		"not an object": {"operations": []any{"x"}},
		"bad op":        {"operations": []any{map[string]any{"op": "move", "path": "a"}}},
	} {
		if _, err := parsePatch(body); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	ops := make([]any, 101)
	for i := range ops {
		ops[i] = map[string]any{"op": "add", "path": "displayName", "value": "x"}
	}
	if _, err := parsePatch(map[string]any{"operations": ops}); err == nil {
		t.Error("101 operations accepted")
	}
}

func TestParsePath(t *testing.T) {
	tests := []struct {
		in         string
		attr, sub  string
		hasFilter  bool
		foreign    bool
		shouldFail bool
	}{
		{in: "userName", attr: "username"},
		{in: "name.givenName", attr: "name", sub: "givenname"},
		{in: `emails[type eq "work"].value`, attr: "emails", sub: "value", hasFilter: true},
		{in: `members[value eq "a]b"]`, attr: "members", hasFilter: true},
		{in: "urn:ietf:params:scim:schemas:core:2.0:User:userName", attr: "username"},
		{in: "URN:IETF:PARAMS:SCIM:SCHEMAS:CORE:2.0:USER:active", attr: "active"},
		{in: "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:manager", foreign: true},
		{in: `emails[type eq "work"`, shouldFail: true},
		{in: `emails[type eq`, shouldFail: true},
		{in: `emails[bad filter].value`, shouldFail: true},
		{in: `name.`, shouldFail: true},
		{in: `.value`, shouldFail: true},
	}
	for _, tc := range tests {
		p, err := parsePath(tc.in)
		if tc.shouldFail {
			if err == nil {
				t.Errorf("%q: want an error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if p.attr != tc.attr || p.sub != tc.sub || (p.filter != nil) != tc.hasFilter || p.foreign != tc.foreign {
			t.Errorf("%q: got %+v", tc.in, p)
		}
	}
}

func memberValuesOf(g *groupChange) []string {
	var out []string
	for _, m := range g.members {
		out = append(out, m.value)
	}
	slices.Sort(out)
	return out
}

func TestGroupPatchMembers(t *testing.T) {
	start := func() *groupChange {
		return &groupChange{members: []member{{value: "u1", display: "One"}, {value: "u2", display: "Two"}, {value: "u3", display: "Three"}}}
	}
	tests := []struct {
		name string
		body string
		want []string
	}{
		{"add", `{"Operations":[{"op":"add","path":"members","value":[{"value":"u4"},{"value":"u1"}]}]}`, []string{"u1", "u2", "u3", "u4"}},
		{"entra remove filter", `{"Operations":[{"op":"Remove","path":"members[value eq \"u2\"]"}]}`, []string{"u1", "u3"}},
		{"remove with value", `{"Operations":[{"op":"remove","path":"members","value":[{"value":"u1"},{"value":"u3"}]}]}`, []string{"u2"}},
		{"remove all", `{"Operations":[{"op":"remove","path":"members"}]}`, nil},
		{"replace", `{"Operations":[{"op":"replace","path":"members","value":[{"value":"u9"}]}]}`, []string{"u9"}},
		{"replace then add", `{"Operations":[{"op":"replace","path":"members","value":[{"value":"u9"}]},{"op":"add","path":"members","value":[{"value":"u8"}]}]}`, []string{"u8", "u9"}},
		{"pathless add", `{"Operations":[{"op":"Add","value":{"members":[{"value":"u7"}]}}]}`, []string{"u1", "u2", "u3", "u7"}},
		{"filter by display", `{"Operations":[{"op":"remove","path":"members[display eq \"three\"]"}]}`, []string{"u1", "u2"}},
		{"untouched", `{"Operations":[{"op":"replace","path":"displayName","value":"X"}]}`, []string{"u1", "u2", "u3"}},
	}
	for _, tc := range tests {
		g := start()
		if err := g.applyOps(patchOps(t, tc.body)); err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := memberValuesOf(g); !slices.Equal(got, tc.want) {
			t.Errorf("%s: members %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestGroupPatchAttributes(t *testing.T) {
	g := &groupChange{}
	if err := g.applyOps(patchOps(t, `{"Operations":[{"op":"Replace","path":"displayName","value":"Analysts"},{"op":"replace","path":"externalId","value":"g1"}]}`)); err != nil {
		t.Fatal(err)
	}
	if str(g.displayName) != "Analysts" || str(g.externalID) != "g1" || g.membersTouched {
		t.Errorf("change = %+v", g)
	}
	err := g.applyOps(patchOps(t, `{"Operations":[{"op":"replace","path":"members","value":[{"display":"no value"}]}]}`))
	if pe, ok := asPatchError(err); !ok || pe.scimType != "invalidValue" {
		t.Errorf("member without value: %v", err)
	}
	err = g.applyOps(patchOps(t, `{"Operations":[{"op":"remove","path":"displayName"}]}`))
	if err == nil {
		t.Error("removing displayName accepted")
	}
}
