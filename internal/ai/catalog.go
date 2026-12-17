// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package ai

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Limits on what is described to the model.
const (
	maxCatalogBytes = 48 << 10
	maxTextRunes    = 160
)

// Catalog is the vocabulary the assistant may use: the visible fields of the
// models a person may query. It is built from the semantic definitions only.
type Catalog struct {
	text       string
	dimensions map[string]*semantic.Dimension
	measures   map[string]bool
	segments   map[string]bool
	// Models and Fields count what was described, for the audit log.
	Models, Fields int
}

// BuildCatalog describes the models of p for which allow(model.DataSource)
// is true. Hidden and deprecated fields and fields tagged as personal data
// are left out, so the model can neither be told about them nor produce a
// query on them.
func BuildCatalog(p *semantic.Project, allow func(dataSource string) bool) *Catalog {
	c := &Catalog{
		dimensions: map[string]*semantic.Dimension{},
		measures:   map[string]bool{},
		segments:   map[string]bool{},
	}
	var b strings.Builder
	for _, m := range p.Models {
		if !allow(m.DataSource) {
			continue
		}
		var sec strings.Builder
		fmt.Fprintf(&sec, "model %s", m.Name)
		writeText(&sec, m.Label, m.Description)
		sec.WriteByte('\n')
		fields := 0
		for _, d := range m.Dimensions {
			if d.Hidden || d.Deprecated || d.PII != semantic.PIINone {
				continue
			}
			id := m.Name + "." + d.Name
			c.dimensions[id] = d
			fields++
			fmt.Fprintf(&sec, "  dimension %s (%s", id, d.Type)
			if isTemporal(d.Type) {
				sec.WriteString(", time: use a grain")
				if len(d.TimeGrains) > 0 {
					sec.WriteString(" of")
					for _, g := range d.TimeGrains {
						sec.WriteString(" " + string(g))
					}
				}
			}
			sec.WriteByte(')')
			writeText(&sec, d.Label, d.Description)
			sec.WriteByte('\n')
		}
		for _, x := range m.Measures {
			if x.Hidden || x.Deprecated {
				continue
			}
			id := m.Name + "." + x.Name
			c.measures[id] = true
			fields++
			fmt.Fprintf(&sec, "  measure %s (%s)", id, x.Agg)
			writeText(&sec, x.Label, x.Description)
			sec.WriteByte('\n')
		}
		for _, x := range m.Metrics {
			id := m.Name + "." + x.Name
			c.measures[id] = true
			fields++
			fmt.Fprintf(&sec, "  measure %s (%s metric)", id, x.Type)
			writeText(&sec, x.Label, x.Description)
			sec.WriteByte('\n')
		}
		for _, s := range m.Segments {
			id := m.Name + "." + s.Name
			c.segments[id] = true
			fields++
			fmt.Fprintf(&sec, "  segment %s", id)
			writeText(&sec, s.Label, s.Description)
			sec.WriteByte('\n')
		}
		if fields == 0 {
			continue
		}
		if b.Len()+sec.Len() > maxCatalogBytes {
			break
		}
		b.WriteString(sec.String())
		c.Models++
		c.Fields += fields
	}
	c.text = b.String()
	return c
}

// Empty reports whether the person may query nothing the assistant can use.
func (c *Catalog) Empty() bool { return c.Fields == 0 }

func isTemporal(t semantic.DataType) bool {
	return t == semantic.TypeDate || t == semantic.TypeTimestamp || t == semantic.TypeTimestampTZ
}

// writeText appends ` - label: description` with control characters and
// newlines removed and the length capped. Definitions are written by
// administrators, but they must not be able to break the prompt's layout.
func writeText(b *strings.Builder, label, desc string) {
	s := oneLine(label)
	if d := oneLine(desc); d != "" {
		if s != "" {
			s += ": "
		}
		s += d
	}
	if s != "" {
		b.WriteString(" - " + s)
	}
}

func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxTextRunes {
		s = string([]rune(s)[:maxTextRunes]) + "…"
	}
	return s
}
