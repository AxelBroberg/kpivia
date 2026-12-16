// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

func TestAddGroupDimension(t *testing.T) {
	m := &semantic.Model{
		Name: "sales", DataSource: "warehouse", Table: &semantic.TableRef{Name: "sales"},
		Dimensions: []*semantic.Dimension{
			{Name: "revenue", Type: semantic.TypeFloat, Column: "rev"},
			{Name: "computed", Type: semantic.TypeFloat, Expr: "${rev} * 2"},
		},
	}
	bk := &grid.BucketStep{Name: "Band", Column: "revenue", Method: grid.BucketEdges, Edges: &grid.EdgeBuckets{Edges: []float64{100, 500}}}
	next, err := addGroupDimension(m, postgres.New(), bk, "revenue_band", "Revenue band", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Dimensions) != 2 || len(next.Dimensions) != 3 {
		t.Fatalf("the original must stay unchanged: %d, %d", len(m.Dimensions), len(next.Dimensions))
	}
	nd := next.Dimensions[2]
	if nd.Name != "revenue_band" || !strings.Contains(nd.Expr, "${rev}") || strings.Contains(nd.Expr, "\x00") {
		t.Fatalf("dimension = %+v", nd)
	}
	if iss := semantic.Validate(&semantic.Project{Version: 1, Models: []*semantic.Model{next}}, semantic.ValidateOptions{}); iss.HasErrors() {
		t.Fatalf("the model must validate: %v", iss)
	}
	// A computed dimension is not a plain column.
	bad := &grid.BucketStep{Name: "B", Column: "computed", Method: grid.BucketEdges, Edges: &grid.EdgeBuckets{Edges: []float64{1}}}
	if _, err := addGroupDimension(m, postgres.New(), bad, "x", "", ""); err == nil {
		t.Fatal("a computed dimension must be refused")
	}
	if _, err := addGroupDimension(m, postgres.New(), bk, "Bad Name", "", ""); err == nil {
		t.Fatal("an invalid name must be refused")
	}
}
