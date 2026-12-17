// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

func TestPrintResultTypesValues(t *testing.T) {
	day := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	tbl := &schedule.Table{
		Columns: []query.Column{
			{Name: "d", Type: "date"}, {Name: "ts", Type: "timestamp"}, {Name: "n", Type: "integer", Label: "N"},
			{Name: "dec", Type: "decimal"}, {Name: "s", Type: "string"},
		},
		Data: [][]any{{day, nil}, {day.Add(90 * time.Minute), nil}, {int64(5), nil}, {"12.50", nil}, {"x", nil}},
	}
	res := printResult(tbl)
	if len(res.Rows) != 2 || res.Columns[2].Label != "N" {
		t.Fatalf("result = %+v", res)
	}
	row := res.Rows[0]
	if row["d"] != "2026-03-04" || row["ts"] != "2026-03-04 01:30" || row["n"] != 5.0 || row["dec"] != 12.5 || row["s"] != "x" {
		t.Errorf("row = %v", row)
	}
	if res.Rows[1]["n"] != nil {
		t.Errorf("a null stays null: %v", res.Rows[1])
	}
}
