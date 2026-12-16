// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/AxelBroberg/kpivia/internal/query"
)

func TestNext(t *testing.T) {
	// Monday 08:00 Stockholm: UTC+1 in winter, UTC+2 in summer.
	for _, c := range []struct {
		after, want string
	}{
		{"2026-12-16T10:00:00Z", "2026-12-21T07:00:00Z"},
		{"2026-06-01T10:00:00Z", "2026-06-08T06:00:00Z"},
	} {
		after, _ := time.Parse(time.RFC3339, c.after)
		got, err := Next("0 8 * * 1", "Europe/Stockholm", after)
		if err != nil || got.Format(time.RFC3339) != c.want {
			t.Errorf("Next after %s = %v, %v; want %s", c.after, got, err, c.want)
		}
	}
	now := time.Now()
	for _, bad := range []struct{ spec, tz string }{
		{"* * * * *", "UTC"}, {"*/2 * * * *", "UTC"}, {"0 8 * *", "UTC"}, {"@daily", "UTC"}, {"0 8 * * 1", "Nowhere/Land"},
		{"0 8 * * 1", "Local"}, {"0 0 31 2 *", "UTC"},
	} {
		if _, err := Next(bad.spec, bad.tz, now); err == nil {
			t.Errorf("Next(%q, %q) accepted", bad.spec, bad.tz)
		}
	}
	if _, err := Next("*/5 * * * *", "UTC", now); err != nil {
		t.Errorf("every five minutes: %v", err)
	}
}

func table() *Table {
	return &Table{
		Columns: []query.Column{{Name: "=name"}, {Name: "n"}},
		Data:    [][]any{{"=HYPERLINK(\"http://evil\")", "plain", nil, "a,b"}, {int64(1), 2.5, nil, "x"}},
	}
}

func TestCSVNeutralisesFormulas(t *testing.T) {
	b, err := table().CSV()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.HasPrefix(s, "'=name,n\n") || !strings.Contains(s, "'=HYPERLINK") || !strings.Contains(s, "\"a,b\",x") {
		t.Errorf("csv:\n%s", s)
	}
}

func TestXLSXRoundTrip(t *testing.T) {
	b, err := table().XLSX()
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.GetRows("Sheet1")
	if err != nil || len(rows) != 5 {
		t.Fatalf("rows = %v, %v", rows, err)
	}
	if rows[1][0] != "=HYPERLINK(\"http://evil\")" {
		t.Errorf("cell = %q", rows[1][0])
	}
	// The cell is text, not a formula.
	if fx, _ := f.GetCellFormula("Sheet1", "A2"); fx != "" {
		t.Errorf("formula stored: %q", fx)
	}
}

func labelled() *Table {
	return &Table{
		Columns: []query.Column{{Name: "sales.region", Label: "Region"}, {Name: "sales.revenue", Label: "Revenue", Format: "#,##0.00"}, {Name: "plain"}},
		Data:    [][]any{{"North"}, {1234.5}, {7.0}},
	}
}

func TestExportsUseDisplayLabels(t *testing.T) {
	b, err := labelled().CSV()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "Region,Revenue,plain\n") {
		t.Errorf("csv header:\n%s", b)
	}
	// CSV keeps the raw number so that it stays machine-readable.
	if !strings.Contains(string(b), "North,1234.5,7") {
		t.Errorf("csv body:\n%s", b)
	}
}

func TestXLSXAppliesNumberFormats(t *testing.T) {
	b, err := labelled().XLSX()
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := f.GetCellValue("Sheet1", "B1"); v != "Revenue" {
		t.Errorf("header = %q", v)
	}
	if v, _ := f.GetCellValue("Sheet1", "B2"); v != "1,234.50" {
		t.Errorf("formatted cell = %q", v)
	}
	if v, _ := f.GetCellValue("Sheet1", "C2"); v != "7" {
		t.Errorf("unformatted cell = %q", v)
	}
}
