// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationSemanticAPI(t *testing.T) {
	a, srv := newAuthApp(t, nil)
	c := newClient(t, srv)
	code, body := c.do("POST", "/api/v1/auth/setup", map[string]any{"email": "ada@example.com", "displayName": "Ada", "password": "glacier-trumpet-velvet"})
	expect(t, "setup", code, 201, body)

	customers := map[string]any{
		"name": "customers", "data_source": "dw", "table": map[string]any{"schema": "shop", "name": "customers"},
		"primary_key": []string{"id"},
		"dimensions": []map[string]any{
			{"name": "id", "type": "integer"},
			{"name": "country", "type": "string"},
			{"name": "email", "type": "string", "pii": "email"},
		},
		"measures": []map[string]any{{"name": "customer_count", "agg": "count"}},
	}
	code, body = c.do("POST", "/api/v1/semantic/models", customers)
	expect(t, "create customers", code, 201, body)
	custID := body["id"].(string)
	if body["version"] != float64(1) {
		t.Fatalf("version = %v", body["version"])
	}

	// Validation errors come back with paths relative to the model.
	orders := map[string]any{
		"name": "orders", "data_source": "dw", "table": map[string]any{"name": "orders"},
		"primary_key": []string{"id"},
		"dimensions":  []map[string]any{{"name": "id", "type": "integer"}, {"name": "status", "type": "strnig"}},
		"measures": []map[string]any{{"name": "revenue", "agg": "sum", "column": "amount", "filters": []map[string]any{
			{"dimension": "customers.id", "op": "in", "values": []any{9007199254740993}},
		}}},
		"joins": []map[string]any{{"model": "customers", "relationship": "many_to_one", "on": []map[string]string{{"from": "customer_id", "to": "id"}}}},
	}
	code, body = c.do("POST", "/api/v1/semantic/models", orders)
	expect(t, "create invalid orders", code, 422, body)
	if body["code"] != "invalid_model" || !strings.Contains(fmt.Sprint(body["issues"]), "dimensions[1].type") {
		t.Fatalf("problem = %v", body)
	}
	code, body = c.do("POST", "/api/v1/semantic/validate", map[string]any{"model": orders})
	expect(t, "validate draft", code, 200, body)
	if body["valid"] != false {
		t.Fatalf("validate = %v", body)
	}
	orders["dimensions"] = []map[string]any{{"name": "id", "type": "integer"}, {"name": "status", "type": "string"}}
	code, body = c.do("POST", "/api/v1/semantic/validate", map[string]any{"model": orders})
	expect(t, "validate fixed draft", code, 200, body)
	if body["valid"] != true {
		t.Fatalf("validate = %v", body)
	}
	code, body = c.do("POST", "/api/v1/semantic/models", orders)
	expect(t, "create orders", code, 201, body)
	ordersID := body["id"].(string)
	// Large integers survive exactly.
	code, body = c.do("GET", "/api/v1/semantic/models/"+ordersID, nil)
	expect(t, "get orders", code, 200, body)
	var def string
	if err := a.DB.QueryRow(t.Context(), `SELECT definition::text FROM semantic_models WHERE name = 'orders'`).Scan(&def); err != nil || !strings.Contains(def, "9007199254740993") {
		t.Fatalf("stored definition lost precision: %s %v", def, err)
	}

	code, body = c.do("GET", "/api/v1/semantic/models", nil)
	expect(t, "list", code, 200, body)

	// Optimistic concurrency.
	customers["label"] = "Customers"
	code, body = c.do("PUT", "/api/v1/semantic/models/"+custID, map[string]any{"version": 1, "model": customers})
	expect(t, "update customers", code, 200, body)
	code, body = c.do("PUT", "/api/v1/semantic/models/"+custID, map[string]any{"version": 1, "model": customers})
	expect(t, "stale update", code, 409, body)
	code, body = c.do("GET", "/api/v1/semantic/models/"+custID+"/versions", nil)
	expect(t, "versions", code, 200, body)

	// Live SQL preview against a draft that is not saved.
	draft := map[string]any{}
	for k, v := range orders {
		draft[k] = v
	}
	draft["measures"] = []map[string]any{{"name": "order_count", "agg": "count"}}
	code, body = c.do("POST", "/api/v1/semantic/compile", map[string]any{
		"dialect": "mysql", "draft": draft,
		"query": map[string]any{"measures": []string{"orders.order_count"}, "dimensions": []map[string]any{{"field": "customers.country"}},
			"filters": []map[string]any{{"field": "customers.country", "op": "eq", "values": []any{"SE"}}}},
	})
	expect(t, "compile preview", code, 200, body)
	if sql := body["sql"].(string); !strings.Contains(sql, "`customers`.`country` = ?") || strings.Contains(sql, "'SE'") {
		t.Fatalf("sql = %s", sql)
	}
	if fmt.Sprint(body["parameters"]) != "[SE]" {
		t.Fatalf("parameters = %v", body["parameters"])
	}
	code, body = c.do("POST", "/api/v1/semantic/compile", map[string]any{"dialect": "postgres", "query": map[string]any{"measures": []string{"orders.nope"}}})
	expect(t, "compile unknown field", code, 422, body)
	if body["code"] != "invalid_query" {
		t.Fatalf("problem = %v", body)
	}

	// Running needs the model's data source; "dw" is not connected in this test.
	code, body = c.do("POST", "/api/v1/semantic/query", map[string]any{"query": map[string]any{"measures": []string{"orders.revenue"}}})
	expect(t, "run without data source", code, 422, body)
	code, body = c.do("POST", "/api/v1/semantic/query", map[string]any{"query": map[string]any{}})
	expect(t, "run empty query", code, 422, body)

	// Data policies.
	code, body = c.do("GET", "/api/v1/semantic/policies", nil)
	expect(t, "get policies", code, 200, body)
	if body["version"] != float64(0) {
		t.Fatalf("policies = %v", body)
	}
	pols := map[string]any{
		"row_policies":    []map[string]any{{"name": "own_country", "model": "customers", "filters": []map[string]any{{"dimension": "country", "op": "in", "user_attribute": "country"}}}},
		"column_policies": []map[string]any{{"name": "no_emails", "pii": []string{"email"}, "action": "mask"}},
	}
	code, body = c.do("PUT", "/api/v1/semantic/policies", map[string]any{"version": 0, "policies": map[string]any{"row_policies": []map[string]any{{"name": "x", "model": "nope", "filters": []any{}}}}})
	expect(t, "invalid policies", code, 422, body)
	if body["code"] != "invalid_policies" {
		t.Fatalf("problem = %v", body)
	}
	code, body = c.do("PUT", "/api/v1/semantic/policies", map[string]any{"version": 0, "policies": pols})
	expect(t, "save policies", code, 200, body)

	// Policies keep their models: deleting customers needs the policy gone
	// (and orders, which joins it).
	code, body = c.do("DELETE", "/api/v1/semantic/models/"+ordersID+"?version=1", nil)
	expect(t, "delete orders", code, 204, body)
	code, body = c.do("DELETE", "/api/v1/semantic/models/"+custID, nil)
	expect(t, "delete without version", code, 400, body)
	code, body = c.do("DELETE", "/api/v1/semantic/models/"+custID+"?version=2", nil)
	expect(t, "delete customers under a policy", code, 422, body)
	if !strings.Contains(fmt.Sprint(body["issues"]), "data_policies.row_policies[0].model") {
		t.Fatalf("issues = %v", body["issues"])
	}
	code, body = c.do("GET", "/api/v1/semantic/models/01940000-0000-7000-8000-0000000000ff", nil)
	expect(t, "get missing", code, 404, body)

	var actions string
	if err := a.DB.QueryRow(t.Context(), `SELECT string_agg(DISTINCT action, ',' ORDER BY action) FROM audit_events WHERE action LIKE 'semantic.%'`).Scan(&actions); err != nil {
		t.Fatal(err)
	}
	if actions != "semantic.model.create,semantic.model.delete,semantic.model.update,semantic.policies.update" {
		t.Fatalf("audit actions = %s", actions)
	}
}
