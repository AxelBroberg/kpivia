// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"testing"
)

// TestIntegrationInputTables drives governed input tables through the HTTP
// API: creation, validation, optimistic concurrency, history and erasure.
func TestIntegrationInputTables(t *testing.T) {
	_, srv := newAuthApp(t, nil)
	c := newClient(t, srv)
	code, body := c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": "glacier-trumpet-velvet"})
	expect(t, "setup", code, 201, body)

	code, body = c.do("POST", "/api/v1/input-tables", map[string]any{
		"slug": "forecast", "name": "Forecast",
		"columns": []map[string]any{
			{"name": "region", "type": "text", "required": true, "unique": true},
			{"name": "amount", "type": "number", "min": 0},
			{"name": "contact", "type": "text", "personal": true},
		},
	})
	expect(t, "create table", code, 201, body)
	table := body["id"].(string)
	if body["level"] != "manage" || body["writeScope"] != "own" {
		t.Fatalf("table = %v", body)
	}
	base := "/api/v1/input-tables/" + table

	code, body = c.do("POST", base+"/rows", map[string]any{"values": map[string]any{"region": "north", "amount": -1}})
	expect(t, "invalid row", code, 422, body)
	code, body = c.do("POST", base+"/rows", map[string]any{"values": map[string]any{"region": "north", "amount": 10, "contact": "ada@example.com"}})
	expect(t, "create row", code, 201, body)
	row := body["id"].(string)

	code, body = c.do("PUT", base+"/rows/"+row, map[string]any{"values": map[string]any{"region": "north", "amount": 12}, "version": 1})
	expect(t, "update row", code, 200, body)
	code, body = c.do("PUT", base+"/rows/"+row, map[string]any{"values": map[string]any{"region": "north", "amount": 13}, "version": 1})
	expect(t, "stale update", code, 409, body)
	code, body = c.do("DELETE", base+"/rows/"+row+"?version=1", nil)
	expect(t, "stale delete", code, 409, body)

	code, body = c.do("GET", base+"/rows", nil)
	expect(t, "list rows", code, 200, body)
	if items := body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["values"].(map[string]any)["amount"] != float64(12) {
		t.Fatalf("rows = %v", body)
	}

	code, body = c.do("GET", base+"/history?rowId="+row, nil)
	expect(t, "history", code, 200, body)
	if items := body["items"].([]any); len(items) != 2 {
		t.Fatalf("history = %v", body)
	}

	code, body = c.do("POST", base+"/erasure", map[string]any{"rowIds": []string{row}})
	expect(t, "erase", code, 200, body)
	if body["rows"] != float64(1) || body["historyEntries"] != float64(2) {
		t.Fatalf("erasure = %v", body)
	}
	code, body = c.do("GET", base+"/history?rowId="+row, nil)
	expect(t, "history after erasure", code, 200, body)
	for _, it := range body["items"].([]any) {
		e := it.(map[string]any)
		if e["erasedAt"] == nil {
			t.Errorf("entry not marked erased: %v", e)
		}
		if after, ok := e["after"].(map[string]any); ok && after["contact"] != nil {
			t.Errorf("personal data remains: %v", after)
		}
	}

	code, body = c.do("GET", base+"/access", nil)
	expect(t, "access", code, 200, body)
	if g := body["grants"].([]any); len(g) != 1 {
		t.Errorf("grants = %v", g)
	}
	code, body = c.do("DELETE", base, nil)
	expect(t, "delete table", code, 204, body)
	code, body = c.do("GET", base, nil)
	expect(t, "deleted table", code, 404, body)
}
