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
	"math"
	"strconv"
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
		// fpdf takes the portrait size and swaps it for "L".
		f.AddPageFormat(orientation(p), fpdf.SizeType{Wd: min(p.Width, p.Height), Ht: max(p.Width, p.Height)})
		f.SetLineWidth(0.2)
		for _, it := range p.Items {
			switch it.Kind {
			case layout.KindText:
				drawBox(f, it)
				drawText(f, it, translate)
			case layout.KindLine:
				setDraw(f, it.BorderColour)
				f.Line(it.X, it.Y, it.X+it.W, it.Y+it.H)
			case layout.KindBox:
				if it.Fill != "" {
					setFill(f, it.Fill)
					f.Rect(it.X, it.Y, it.W, it.H, "F")
				}
				setDraw(f, it.BorderColour)
				f.Rect(it.X, it.Y, it.W, it.H, "D")
			case layout.KindWedge:
				drawWedge(f, it)
			}
			f.SetDrawColor(0, 0, 0)
			f.SetLineWidth(0.2)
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
	if it.Italic {
		style += "I"
	}
	family := "Helvetica"
	switch it.Font {
	case "serif":
		family = "Times"
	case "mono":
		family = "Courier"
	}
	f.SetFont(family, style, size)
	if r, g, b, ok := rgb(it.Colour); ok {
		f.SetTextColor(r, g, b)
	} else {
		f.SetTextColor(0, 0, 0)
	}
	// The built-in fonts have no narrow no-break space (French grouping).
	text := fit(f, translate(strings.NewReplacer("\n", " ", "\u202f", "\u00a0").Replace(it.Text)), it.W)
	align := "L"
	switch it.Align {
	case "right":
		align = "R"
	case "center", "centre": //nolint:misspell // CSS-style alignment value
		align = "C"
	}
	h := it.H
	if h <= 0 {
		h = size * 0.3528 * 1.2
	}
	x, w := it.X, it.W
	if glyph := statusGlyph[it.Icon]; glyph != "" {
		iconW := size * 0.3528
		if w > iconW {
			// The icon stands just before the text, wherever it is aligned.
			text = fit(f, text, w-iconW)
			free := max(w-iconW-f.GetStringWidth(text)-2*f.GetCellMargin(), 0)
			switch align {
			case "R":
				x += free
			case "C":
				x += free / 2
			}
			f.SetFont("ZapfDingbats", "", size*0.8)
			f.SetXY(x+f.GetCellMargin()/2, it.Y)
			f.CellFormat(iconW, h, glyph, "", 0, "LM", false, 0, "")
			f.SetFont(family, style, size)
			x, w, align = x+iconW, f.GetStringWidth(text)+2*f.GetCellMargin(), "L"
		}
	}
	f.SetXY(x, it.Y)
	f.CellFormat(w, h, text, "", 0, align+"M", false, 0, "")
}

// statusGlyph is the ZapfDingbats code of a status: the circle, triangle,
// diamond and cross the screen shows.
var statusGlyph = map[string]string{"good": "l", "warning": "s", "serious": "u", "critical": "6"}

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

// drawBox paints an item's fill and border.
func drawBox(f *fpdf.Fpdf, it layout.Item) {
	if it.Fill != "" {
		setFill(f, it.Fill)
		f.Rect(it.X, it.Y, it.W, it.H, "F")
	}
	if it.Border == "" {
		return
	}
	setDraw(f, it.BorderColour)
	f.SetLineWidth(it.BorderWidth)
	for _, side := range it.Border {
		switch side {
		case 'l':
			f.Line(it.X, it.Y, it.X, it.Y+it.H)
		case 't':
			f.Line(it.X, it.Y, it.X+it.W, it.Y)
		case 'r':
			f.Line(it.X+it.W, it.Y, it.X+it.W, it.Y+it.H)
		case 'b':
			f.Line(it.X, it.Y+it.H, it.X+it.W, it.Y+it.H)
		}
	}
	f.SetLineWidth(0.2)
	f.SetDrawColor(0, 0, 0)
}

func setFill(f *fpdf.Fpdf, hex string) {
	if r, g, b, ok := rgb(hex); ok {
		f.SetFillColor(r, g, b)
	}
}

func setDraw(f *fpdf.Fpdf, hex string) {
	if r, g, b, ok := rgb(hex); ok {
		f.SetDrawColor(r, g, b)
	} else {
		f.SetDrawColor(0, 0, 0)
	}
}

// rgb parses "#rrggbb".
func rgb(hex string) (r, g, b int, ok bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16), int(v >> 8 & 0xff), int(v & 0xff), true
}

// drawWedge fills a pie slice (or donut segment) as a polygon: the arc is
// approximated by points at most 3 degrees apart.
func drawWedge(f *fpdf.Fpdf, it layout.Item) {
	cx, cy := it.X+it.W/2, it.Y+it.H/2
	r := math.Min(it.W, it.H) / 2
	sweep := it.End - it.Start
	if r <= 0 || sweep <= 0 {
		return
	}
	pt := func(deg, rad float64) fpdf.PointType {
		a := deg * math.Pi / 180
		return fpdf.PointType{X: cx + rad*math.Sin(a), Y: cy - rad*math.Cos(a)}
	}
	n := max(int(math.Ceil(sweep/3)), 1)
	var pts []fpdf.PointType
	for i := 0; i <= n; i++ {
		pts = append(pts, pt(it.Start+sweep*float64(i)/float64(n), r))
	}
	if it.Inner > 0 {
		for i := n; i >= 0; i-- {
			pts = append(pts, pt(it.Start+sweep*float64(i)/float64(n), r*it.Inner))
		}
	} else if sweep < 360 {
		pts = append(pts, fpdf.PointType{X: cx, Y: cy})
	}
	style := "D"
	if it.Fill != "" {
		setFill(f, it.Fill)
		style = "F"
	}
	f.Polygon(pts, style)
	if it.BorderColour != "" {
		setDraw(f, it.BorderColour)
		f.Polygon(pts, "D")
	}
}
