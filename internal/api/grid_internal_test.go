// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/grid"
)

func TestGridQueryFromAPI(t *testing.T) {
	var in gen.GridQuery
	body := `{
	  "base": {"measures": ["orders.revenue"], "dimensions": [{"field": "orders.region"}], "time_zone": "Europe/Stockholm"},
	  "steps": [
	    {"id": "band", "op": "bucket", "bucket": {"name": "Band", "column": "orders.revenue", "method": "edges", "edges": {"edges": [100, 500]}}},
	    {"id": "g", "op": "group", "group": {"by": ["Band"], "aggregates": [{"name": "Total", "expression": "SUM(orders.revenue)"}], "subtotals": true}},
	    {"id": "area", "op": "bucket", "bucket": {"name": "Area", "column": "orders.region", "method": "values", "values": {"groups": [{"label": "N", "values": ["SE", 5]}]}}}
	  ],
	  "limit": 50, "totals": true, "timeZone": "UTC"
	}`
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	q, err := gridQueryFromAPI(&in)
	if err != nil {
		t.Fatal(err)
	}
	if q.Base.Measures[0] != "orders.revenue" || q.Base.TimeZone != "Europe/Stockholm" || q.Limit != 50 || !q.Totals {
		t.Fatalf("base/paging not mapped: %+v", q)
	}
	if len(q.Steps) != 3 || q.Steps[0].Bucket.Edges.Edges[1] != 500 || !q.Steps[1].Group.Subtotals || q.Steps[1].Group.Aggregates[0].Expression != "SUM(orders.revenue)" {
		t.Fatalf("steps not mapped: %+v", q.Steps)
	}
	if v := q.Steps[2].Bucket.Values.Groups[0].Values; len(v) != 2 || v[0] != "SE" {
		t.Fatalf("values: %#v", v)
	}

	in.Steps = &[]gen.GridStep{{Id: "x", Op: "group"}}
	if _, err := gridQueryFromAPI(&in); err == nil || !strings.Contains(err.Error(), `needs the "group"`) {
		t.Fatalf("a step without its spec must be rejected: %v", err)
	}
}

func TestCheckGridFormulaHandler(t *testing.T) {
	s := NewServer(Deps{})
	body := gen.GridFormulaCheckRequest{Expression: "SUM(revnue)"}
	body.Columns = append(body.Columns, struct {
		Name string               `json:"name"`
		Type gen.ResultColumnType `json:"type"`
	}{Name: "revenue", Type: "float"})
	resp, err := s.CheckGridFormula(t.Context(), gen.CheckGridFormulaRequestObject{Body: &body})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := resp.VisitCheckGridFormulaResponse(rec); err != nil {
		t.Fatal(err)
	}
	var got gen.GridFormulaCheck
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Valid || len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "unknown_column" || got.Diagnostics[0].Start == nil {
		t.Fatalf("%s", rec.Body.String())
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestListGridFunctionsHandler(t *testing.T) {
	resp, err := NewServer(Deps{}).ListGridFunctions(t.Context(), gen.ListGridFunctionsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := resp.VisitListGridFunctionsResponse(rec); err != nil {
		t.Fatal(err)
	}
	var got gen.GridFunctionList
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var sumifs *gen.GridFunction
	for i, f := range got.Functions {
		if f.Name == "SUMIFS" {
			sumifs = &got.Functions[i]
		}
	}
	if got.Version == "" || sumifs == nil || sumifs.Args == nil || sumifs.Examples == nil || sumifs.Category != "aggregate" {
		t.Fatalf("functions: %s", rec.Body.String())
	}
}

func TestGridFailureIsA200WithTheStepDiagnostic(t *testing.T) {
	steps := []grid.Step{{ID: "a"}, {ID: "b"}, {ID: "c", Disabled: true}, {ID: "d"}}
	fail := gridFailure{steps: steps, failed: &grid.StepError{StepID: "b", Diag: &grid.Diagnostic{Severity: "error", Code: "unknown_column", Message: "m", Start: 3, End: 9}}}
	rec := httptest.NewRecorder()
	if err := fail.VisitRunGridQueryResponse(rec); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Steps []gridStepJSON `json:"steps"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []string{"ok", "error", "disabled", "skipped"}
	for i, s := range got.Steps {
		if s.Status != want[i] {
			t.Fatalf("step %d is %s, want %s", i, s.Status, want[i])
		}
	}
	if got.Steps[1].Error == nil || *got.Steps[1].Error.Start != 3 {
		t.Fatalf("diagnostic lost: %+v", got.Steps[1])
	}
}
