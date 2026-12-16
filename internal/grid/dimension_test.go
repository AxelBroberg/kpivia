// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid_test

import (
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	sqlitedialect "github.com/AxelBroberg/kpivia/internal/semantic/dialect/sqlite"
)

func TestBucketDimension(t *testing.T) {
	db := openSales(t)
	cols := []grid.Column{{Name: "revenue", Type: semantic.TypeFloat}, {Name: "region", Type: semantic.TypeString}}
	src := map[string]string{"revenue": "revenue", "region": "region"}
	cases := []*grid.BucketStep{
		{Name: "Band", Column: "revenue", Method: grid.BucketEdges, Edges: &grid.EdgeBuckets{Edges: []float64{100, 500}}},
		{Name: "Tier", Method: grid.BucketConditions, Conditions: &grid.ConditionTiers{Tiers: []grid.Tier{{When: `region = "North" AND revenue > 100`, Label: "Big N"}}, Otherwise: "O'Rest"}},
	}
	for _, bk := range cases {
		de, err := grid.BucketDimension(sqlitedialect.New(), cols, src, bk)
		if err != nil {
			t.Fatalf("%s: %v", bk.Name, err)
		}
		if strings.Contains(de.Expr, "\x00") || !strings.Contains(de.Expr, "${") {
			t.Fatalf("%s: expression = %s", bk.Name, de.Expr)
		}
		sqlText := strings.NewReplacer("${revenue}", "revenue", "${region}", "region").Replace(de.Expr)
		rows, err := db.Query("SELECT " + sqlText + " FROM sales")
		if err != nil {
			t.Fatalf("%s: %v\n%s", bk.Name, err, sqlText)
		}
		n := 0
		for rows.Next() {
			n++
		}
		_ = rows.Close()
		if n != 9 {
			t.Fatalf("%s: %d rows", bk.Name, n)
		}
	}
	if _, err := grid.BucketDimension(sqlitedialect.New(), cols, map[string]string{}, cases[0]); err == nil {
		t.Fatal("an unmapped column must be refused")
	}
	if _, err := grid.BucketDimension(sqlitedialect.New(), cols, src, &grid.BucketStep{Name: "Q", Column: "revenue", Method: grid.BucketQuantile}); err == nil {
		t.Fatal("quantile groups cannot be saved")
	}
}
