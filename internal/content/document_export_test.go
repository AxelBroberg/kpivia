// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"testing"
)

func TestExportTablesPivotsACrossTable(t *testing.T) {
	def := json.RawMessage(`{"queries":[{"id":"q1","name":"Volumes"}],"reports":[{"id":"r1","name":"R","blocks":[
{"id":"b1","type":"table","kind":"cross","queryId":"q1","assignment":{"rows":["month","pol"],"columns":["year"],"values":["teu"]}},
{"id":"c1","type":"cell","kind":"text","text":"Title"}]}]}`)
	row := func(month int64, pol, pod string, year, teu int64) map[string]any {
		return map[string]any{"month": month, "pol": pol, "pod": pod, "year": year, "teu": teu}
	}
	results := map[string]PrintResult{"q1": {
		Columns: []PrintColumn{{Name: "month", Label: "Marketing Month", Type: "integer"}, {Name: "pol", Label: "POL", Type: "string"}, {Name: "pod", Type: "string"}, {Name: "year", Type: "integer"}, {Name: "teu", Label: "Teu", Type: "integer"}},
		Rows:    []map[string]any{row(1, "ANTWERP", "a", 2025, 10), row(1, "ANTWERP", "b", 2025, 5), row(1, "ANTWERP", "a", 2026, 7), row(2, "BALTIMORE", "a", 2026, 3)},
	}}
	tables, notes, err := ExportTables(def, "r1", results)
	if err != nil || len(notes) != 0 || len(tables) != 1 {
		t.Fatalf("tables = %d, notes = %v, err = %v", len(tables), notes, err)
	}
	got := tables[0]
	var labels []string
	for _, c := range got.Columns {
		labels = append(labels, c.Label)
	}
	want, _ := json.Marshal([]string{"Marketing Month", "POL", "2025", "2026"})
	if have, _ := json.Marshal(labels); string(have) != string(want) || got.Name != "Volumes" {
		t.Errorf("columns = %s of %q, want %s", have, got.Name, want)
	}
	rows, _ := json.Marshal(got.Rows)
	if want := `[{"c0":15,"c1":7,"r0":1,"r1":"ANTWERP"},{"c1":3,"r0":2,"r1":"BALTIMORE"}]`; string(rows) != want {
		t.Errorf("rows = %s, want %s", rows, want)
	}
}

func TestExportTablesSectionAndLeftOutColumns(t *testing.T) {
	def := json.RawMessage(`{"queries":[{"id":"q1","name":"Sales"}],"reports":[{"id":"r1","name":"R",
"sections":[{"id":"s1","dimension":"region","queryId":"q1"}],
"blocks":[{"id":"t1","type":"table","kind":"vertical","queryId":"q1","sectionId":"s1","assignment":{"fields":["revenue","v:x"]},"sorts":[{"field":"revenue","dir":"desc"}]}]}]}`)
	results := map[string]PrintResult{"q1": {
		Columns: []PrintColumn{{Name: "region", Type: "string"}, {Name: "revenue", Type: "integer"}},
		Rows:    []map[string]any{{"region": "S", "revenue": int64(30)}, {"region": "N", "revenue": int64(10)}, {"region": "N", "revenue": int64(20)}},
	}}
	tables, notes, err := ExportTables(def, "r1", results)
	if err != nil || len(tables) != 1 || len(notes) != 1 {
		t.Fatalf("tables = %d, notes = %v, err = %v", len(tables), notes, err)
	}
	rows, _ := json.Marshal(tables[0].Rows)
	if want := `[{"region":"N","revenue":20},{"region":"N","revenue":10},{"region":"S","revenue":30}]`; string(rows) != want {
		t.Errorf("rows = %s, want %s", rows, want)
	}
}
