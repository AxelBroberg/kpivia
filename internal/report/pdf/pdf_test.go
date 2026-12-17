// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package pdf

import (
	"bytes"
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/report/layout"
)

func samplePages() []layout.Page {
	return []layout.Page{
		{Number: 1, Width: 210, Height: 297, Items: []layout.Item{
			{Kind: layout.KindText, X: 10, Y: 10, W: 100, H: 6, Text: "Försäljning Åre 2026", Bold: true, Size: 14},
			{Kind: layout.KindText, X: 10, Y: 20, W: 30, H: 5, Text: "1 234,50", Align: "right"},
			{Kind: layout.KindText, X: 10, Y: 30, W: 20, H: 5, Text: "a very long text that cannot fit in the box"},
			{Kind: layout.KindLine, X: 10, Y: 40, W: 190},
			{Kind: layout.KindBox, X: 10, Y: 45, W: 50, H: 20},
		}},
		{Number: 2, Width: 210, Height: 297},
	}
}

func TestRenderProducesDeterministicPDF(t *testing.T) {
	a, err := Render(samplePages(), Meta{Title: "Sales"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(a, []byte("%PDF-")) || !bytes.Contains(a, []byte("%%EOF")) {
		t.Fatalf("not a PDF: %q", a[:20])
	}
	if n := bytes.Count(a, []byte("/Type /Page\n")); n != 2 {
		t.Errorf("pages = %d, want 2", n)
	}
	b, err := Render(samplePages(), Meta{Title: "Sales"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Error("output is not deterministic")
	}
}

func TestRenderLandscapeAndEmpty(t *testing.T) {
	out, err := Render([]layout.Page{{Number: 1, Width: 297, Height: 210}}, Meta{})
	if err != nil || !bytes.Contains(out, []byte("[0 0 841.89 595.28]")) {
		t.Fatalf("landscape: %v", err)
	}
	if _, err := Render(nil, Meta{}); !errors.Is(err, ErrEmpty) {
		t.Fatalf("empty: %v", err)
	}
}

func TestRenderFromLayout(t *testing.T) {
	def := `{"schemaVersion":1,"page":{"size":"A4","orientation":"portrait"},
"bands":[{"id":"d","type":"detail","height":8,"elements":[{"type":"field","field":"n","x":0,"y":0,"w":40,"h":6}]}]}`
	var rows []layout.Row
	for i := 0; i < 100; i++ {
		rows = append(rows, layout.Row{"n": float64(i)})
	}
	pages, err := layout.Layout([]byte(def), rows)
	if err != nil || len(pages) < 2 {
		t.Fatalf("layout: %v, %d pages", err, len(pages))
	}
	out, err := Render(pages, Meta{Title: "Numbers"})
	if err != nil || !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatalf("render: %v", err)
	}
}

func TestRenderWedges(t *testing.T) {
	page := layout.Page{Number: 1, Width: 210, Height: 297, Items: []layout.Item{
		{Kind: layout.KindWedge, X: 10, Y: 10, W: 50, H: 50, Start: 0, End: 120, Fill: "#2563eb", BorderColour: "#ffffff"},
		{Kind: layout.KindWedge, X: 10, Y: 10, W: 50, H: 50, Start: 120, End: 360, Fill: "#f97316", Inner: 0.5},
	}}
	doc, err := Render([]layout.Page{page}, Meta{Title: "Pie"})
	if err != nil || !bytes.HasPrefix(doc, []byte("%PDF-")) {
		t.Fatalf("render: %v", err)
	}
	empty, _ := Render([]layout.Page{{Number: 1, Width: 210, Height: 297}}, Meta{Title: "Pie"})
	if len(doc) <= len(empty) {
		t.Errorf("wedges added no content: %d <= %d bytes", len(doc), len(empty))
	}
}
