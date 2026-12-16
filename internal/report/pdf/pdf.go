// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package pdf draws laid-out report pages (internal/report/layout) as a PDF.
// It is pure Go: no browser, no network and no files are used, and the same
// input gives the same bytes (fixed creation date), so output can be tested
// and cached. Text uses the PDF core fonts (Helvetica) in Windows-1252, which
// covers western European languages including Swedish, German and French.
package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/AxelBroberg/kpivia/internal/report/layout"
)

// ErrEmpty is returned when there are no pages to draw.
var ErrEmpty = errors.New("pdf: no pages")

// Meta is the document information embedded in the file.
type Meta struct {
	Title string
	// Created is the creation date; zero uses a fixed date so output is
	// deterministic.
	Created time.Time
}

const defaultSize = 10.0

// Render draws pages as a PDF document.
func Render(pages []layout.Page, meta Meta) ([]byte, error) {
	if len(pages) == 0 {
		return nil, ErrEmpty
	}
	created := meta.Created
	if created.IsZero() {
		created = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	f := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: pages[0].Width, Ht: pages[0].Height}})
	f.SetCompression(true)
	f.SetCatalogSort(true)
	f.SetCreationDate(created)
	f.SetModificationDate(created)
	f.SetTitle(tr(f, meta.Title), false)
	f.SetCreator("Kpivia", false)
	f.SetAutoPageBreak(false, 0)
	f.SetMargins(0, 0, 0)
	translate := f.UnicodeTranslatorFromDescriptor("")
	for _, p := range pages {
		f.AddPageFormat(orientation(p), fpdf.SizeType{Wd: p.Width, Ht: p.Height})
		f.SetLineWidth(0.2)
		for _, it := range p.Items {
			switch it.Kind {
			case layout.KindText:
				drawText(f, it, translate)
			case layout.KindLine:
				f.Line(it.X, it.Y, it.X+it.W, it.Y+it.H)
			case layout.KindBox:
				f.Rect(it.X, it.Y, it.W, it.H, "D")
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Output(&buf); err != nil {
		return nil, fmt.Errorf("pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func orientation(p layout.Page) string {
	if p.Width > p.Height {
		return "L"
	}
	return "P"
}

func tr(f *fpdf.Fpdf, s string) string { return f.UnicodeTranslatorFromDescriptor("")(s) }

func drawText(f *fpdf.Fpdf, it layout.Item, translate func(string) string) {
	size := it.Size
	if size <= 0 {
		size = defaultSize
	}
	style := ""
	if it.Bold {
		style = "B"
	}
	f.SetFont("Helvetica", style, size)
	text := fit(f, translate(strings.ReplaceAll(it.Text, "\n", " ")), it.W)
	align := "L"
	switch it.Align {
	case "right":
		align = "R"
	case "center", "centre": //nolint:misspell // CSS-style alignment value
		align = "C"
	}
	f.SetXY(it.X, it.Y)
	h := it.H
	if h <= 0 {
		h = size * 0.3528 * 1.2
	}
	f.CellFormat(it.W, h, text, "", 0, align+"M", false, 0, "")
}

// fit shortens text with an ellipsis so it never runs outside its box.
func fit(f *fpdf.Fpdf, s string, w float64) string {
	if w <= 0 || f.GetStringWidth(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if c := string(r) + "..."; f.GetStringWidth(c) <= w {
			return c
		}
	}
	return ""
}
