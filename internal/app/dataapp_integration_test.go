// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"testing"
)

// TestIntegrationDataApps drives a data app through the HTTP API: the app is a
// versioned content item, requests point at an input table row, the author may
// not approve their own request, and every action lands in the trail.
func TestIntegrationDataApps(t *testing.T) {
	_, srv := newAuthApp(t, nil)
	c := newClient(t, srv)
	code, body := c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": "glacier-trumpet-velvet"})
	expect(t, "setup", code, 201, body)

	code, body = c.do("POST", "/api/v1/input-tables", map[string]any{
		"slug": "budget", "name": "Budget",
		"columns": []map[string]any{{"name": "team", "type": "text", "required": true}},
	})
	expect(t, "create table", code, 201, body)
	table := body["id"].(string)
	code, body = c.do("POST", "/api/v1/input-tables/"+table+"/rows", map[string]any{"values": map[string]any{"team": "sales"}})
	expect(t, "create row", code, 201, body)
	row := body["id"].(string)

	def := map[string]any{
		"schemaVersion": 1,
		"pages":         []map[string]any{{"id": "main", "name": "Budget requests"}},
		"cards": []map[string]any{
			{"id": "form", "tab": "main", "type": "input_form", "inputTableId": table, "x": 0, "y": 0, "w": 6, "h": 6},
			{"id": "inbox", "tab": "main", "type": "requests", "x": 6, "y": 0, "w": 6, "h": 6, "visibleTo": []string{"editor", "admin"}},
		},
		"actions": []map[string]any{
			{"id": "submit", "type": "submit", "label": "Ask for approval"},
			{"id": "approve", "type": "approve", "label": "Approve", "visibleTo": []string{"admin"}},
			{"id": "comment", "type": "comment", "label": "Comment"},
		},
		"approval": map[string]any{"inputTableId": table, "approverRoles": []string{"admin"}},
	}
	code, body = c.do("POST", "/api/v1/data-apps", map[string]any{"name": "Budget approvals", "definition": map[string]any{"schemaVersion": 1, "pages": []any{}}})
	expect(t, "invalid app", code, 422, body)
	bad := map[string]any{"schemaVersion": 1, "pages": []map[string]any{{"id": "p", "name": "x"}},
		"webhooks": []map[string]any{{"id": "w", "name": "w", "url": "http://insecure.example.com"}}}
	code, body = c.do("POST", "/api/v1/data-apps", map[string]any{"name": "Bad", "definition": bad})
	expect(t, "http webhook", code, 422, body)
	code, body = c.do("POST", "/api/v1/data-apps", map[string]any{"name": "Budget approvals", "definition": def})
	expect(t, "create app", code, 201, body)
	app := body["id"].(string)
	if body["kind"] != "app" || body["version"] != float64(1) {
		t.Fatalf("app = %v", body)
	}
	base := "/api/v1/data-apps/" + app

	code, body = c.do("POST", base+"/requests", map[string]any{"actionId": "submit", "rowId": row, "comment": "please"})
	expect(t, "submit", code, 201, body)
	req := body["id"].(string)
	if body["state"] != "pending" {
		t.Fatalf("request = %v", body)
	}
	code, body = c.do("POST", base+"/requests", map[string]any{"actionId": "submit", "rowId": row})
	expect(t, "second open request", code, 409, body)
	code, body = c.do("POST", base+"/requests/"+req+"/actions", map[string]any{"actionId": "approve"})
	expect(t, "approve own request", code, 403, body)
	code, body = c.do("POST", base+"/requests/"+req+"/actions", map[string]any{"actionId": "nope"})
	expect(t, "unknown action", code, 404, body)
	code, body = c.do("POST", base+"/requests/"+req+"/actions", map[string]any{"actionId": "comment"})
	expect(t, "comment without text", code, 422, body)
	code, body = c.do("POST", base+"/requests/"+req+"/actions", map[string]any{"actionId": "comment", "comment": "looks fine"})
	expect(t, "comment", code, 200, body)

	code, body = c.do("GET", base+"/requests?state=pending", nil)
	expect(t, "list", code, 200, body)
	if items := body["items"].([]any); len(items) != 1 {
		t.Fatalf("requests = %v", body)
	}
	code, body = c.do("GET", base+"/requests/"+req+"/events", nil)
	expect(t, "events", code, 200, body)
	if items := body["items"].([]any); len(items) != 2 || items[0].(map[string]any)["action"] != "submit" || items[1].(map[string]any)["action"] != "comment" {
		t.Fatalf("events = %v", body)
	}
	code, body = c.do("GET", base+"/viewer", nil)
	expect(t, "viewer roles", code, 200, body)
	if roles := body["roles"].([]any); len(roles) != 1 || roles[0] != "admin" {
		t.Fatalf("roles = %v", body)
	}
	code, body = c.do("GET", "/api/v1/data-apps/00000000-0000-7000-8000-000000000000/requests", nil)
	expect(t, "unknown app", code, 404, body)
}
