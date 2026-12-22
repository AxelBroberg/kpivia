// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"strings"
	"unicode"

	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// annotateColumns gives the columns of a semantic result the display label
// and number format of their field, so exports show "Revenue" and a
// formatted number instead of "sales.revenue". It is best effort: when the
// semantic layer is unavailable the plain names stay.
func (s *Server) annotateColumns(ctx context.Context, t *schedule.Table) {
	byName := s.columnMeta(ctx)
	for i := range t.Columns {
		if m, ok := byName[t.Columns[i].Name]; ok {
			t.Columns[i].Label, t.Columns[i].Format, t.Columns[i].Combine = m.label, m.format, m.combine
		}
	}
}

// fieldMeta is what a result column takes from its semantic field.
type fieldMeta struct {
	label, format string
	// combine is how values of several rows make one: empty to add them up,
	// "min", "max", or "none" for an average, a distinct count or a metric.
	combine string
}

func combineOf(agg semantic.AggFunc) string {
	switch agg {
	case semantic.AggSum, semantic.AggCount:
		return ""
	case semantic.AggMin:
		return "min"
	case semantic.AggMax:
		return "max"
	default:
		return "none"
	}
}

// columnMeta maps the names of semantic fields ("revenue" and
// "sales.revenue") to their display label and number format. Best effort:
// without the semantic layer the map is empty.
func (s *Server) columnMeta(ctx context.Context) map[string]fieldMeta {
	st, err := s.semanticStore()
	if err != nil {
		return nil
	}
	p, err := st.Project(ctx)
	if err != nil || p == nil {
		return nil
	}
	byName := map[string]fieldMeta{}
	add := func(model, name string, m fieldMeta) {
		if m.label == "" {
			m.label = readableName(name)
		}
		byName[name] = m
		byName[model+"."+name] = m
	}
	for _, m := range p.Models {
		for _, d := range m.Dimensions {
			add(m.Name, d.Name, fieldMeta{label: d.Label, format: d.Format})
		}
		for _, x := range m.Measures {
			add(m.Name, x.Name, fieldMeta{label: x.Label, format: x.Format, combine: combineOf(x.Agg)})
		}
		for _, x := range m.Metrics {
			add(m.Name, x.Name, fieldMeta{label: x.Label, format: x.Format, combine: "none"})
		}
	}
	return byName
}

// readableName is the heading of a field without a label: "order_date"
// becomes "Order date".
func readableName(name string) string {
	words := []rune(strings.TrimSpace(strings.ReplaceAll(name, "_", " ")))
	if len(words) == 0 {
		return name
	}
	words[0] = unicode.ToUpper(words[0])
	return string(words)
}
