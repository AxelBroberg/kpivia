// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	ok := func() *Query {
		return &Query{Steps: []Step{
			{ID: "band", Op: OpBucket, Bucket: &BucketStep{Name: "Revenue band", Column: "revenue", Method: BucketEdges, Edges: &EdgeBuckets{Edges: []float64{100, 500}}}},
			{ID: "by_band", Op: OpGroup, Group: &GroupStep{By: []string{"Revenue band"}, Aggregates: []Aggregate{{Name: "Total", Expression: "SUM(revenue)"}}}},
			{ID: "big", Op: OpKeepGroups, KeepGroups: &KeepGroupsStep{By: []string{"region"}, Condition: "SUM(revenue) > 1000"}},
			{ID: "top3", Op: OpTopN, TopN: &TopNStep{N: 3, RankBy: "revenue", By: []string{"region"}}},
		}}
	}
	if err := ok().Validate(); err != nil {
		t.Fatalf("valid query rejected: %v", err)
	}

	tests := []struct {
		name string
		edit func(q *Query)
		want string
	}{
		{"bad id", func(q *Query) { q.Steps[0].ID = "Band" }, "steps[0].id"},
		{"duplicate id", func(q *Query) { q.Steps[1].ID = "band" }, "used by an earlier step"},
		{"unknown op", func(q *Query) { q.Steps[0].Op = "drop" }, `unknown op "drop"`},
		{"missing spec", func(q *Query) { q.Steps[2].KeepGroups = nil }, `needs the "keepGroups"`},
		{"extra spec", func(q *Query) { q.Steps[2].Filter = &FilterStep{Expression: "a"} }, "must not carry filter"},
		{"empty formula", func(q *Query) { q.Steps[1].Group.Aggregates[0].Expression = " " }, "must not be empty"},
		{"edges unsorted", func(q *Query) { q.Steps[0].Bucket.Edges.Edges = []float64{5, 5} }, "strictly ascending"},
		{"edge labels", func(q *Query) { q.Steps[0].Bucket.Edges.Labels = []string{"a", "b"} }, "needs 3 labels"},
		{"wrong method spec", func(q *Query) { q.Steps[0].Bucket.Method = BucketWidth }, `needs the "width"`},
		{"top n zero", func(q *Query) { q.Steps[3].TopN.N = 0 }, "topN.n"},
		{"limit", func(q *Query) { q.Limit = MaxPageSize + 1 }, "limit"},
		{"too many steps", func(q *Query) { q.Steps = make([]Step, MaxSteps+1) }, "at most 200 steps"},
		{"nul in name", func(q *Query) { q.Steps[1].Group.By[0] = "a\x00b" }, "valid text"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q := ok()
			tc.edit(q)
			err := q.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestValidateConditionsRejectColumn(t *testing.T) {
	q := &Query{Steps: []Step{{ID: "tier", Op: OpBucket, Bucket: &BucketStep{
		Name: "Tier", Column: "x", Method: BucketConditions,
		Conditions: &ConditionTiers{Tiers: []Tier{{When: "revenue > 5", Label: "big"}}},
	}}}}
	if err := q.Validate(); err == nil || !strings.Contains(err.Error(), "not used by conditions") {
		t.Fatalf("got %v", err)
	}
}

func TestValidatePivot(t *testing.T) {
	good := func() *Query {
		return &Query{Steps: []Step{{ID: "pv", Op: OpPivot, Pivot: &PivotStep{
			Rows: []string{"region"}, Columns: []string{"year"},
			Values: []PivotValue{{Name: "Revenue", Expression: "SUM(revenue)", ShowAs: ShowPercentOfRow}},
			Totals: PivotTotals{Rows: true, Columns: true, Grand: true},
		}}}}
	}
	if err := good().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		edit func(p *PivotStep)
		want string
	}{
		"no columns":  {func(p *PivotStep) { p.Columns = nil }, "pivot.columns"},
		"no values":   {func(p *PivotStep) { p.Values = nil }, "pivot.values"},
		"bad show":    {func(p *PivotStep) { p.Values[0].ShowAs = "x" }, "showAs"},
		"max columns": {func(p *PivotStep) { p.MaxColumns = 201 }, "maxColumns"},
		"grand alone": {func(p *PivotStep) { p.Totals = PivotTotals{Grand: true} }, "grand"},
		"duplicate":   {func(p *PivotStep) { p.Columns = []string{"region"} }, "more than once"},
		"sort":        {func(p *PivotStep) { p.ColumnSort = "random" }, "columnSort"},
	} {
		t.Run(name, func(t *testing.T) {
			q := good()
			tc.edit(q.Steps[0].Pivot)
			if err := q.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
