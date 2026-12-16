// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"

	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// annotateColumns gives the columns of a semantic result the display label
// and number format of their field, so exports show "Revenue" and a
// formatted number instead of "sales.revenue". It is best effort: when the
// semantic layer is unavailable the plain names stay.
func (s *Server) annotateColumns(ctx context.Context, t *schedule.Table) {
	st, err := s.semanticStore()
	if err != nil {
		return
	}
	p, err := st.Project(ctx)
	if err != nil || p == nil {
		return
	}
	type meta struct{ label, format string }
	byName := map[string]meta{}
	add := func(model, name, label, format string) {
		m := meta{label: label, format: format}
		byName[name] = m
		byName[model+"."+name] = m
	}
	for _, m := range p.Models {
		for _, d := range m.Dimensions {
			add(m.Name, d.Name, d.Label, d.Format)
		}
		for _, x := range m.Measures {
			add(m.Name, x.Name, x.Label, x.Format)
		}
		for _, x := range m.Metrics {
			add(m.Name, x.Name, x.Label, x.Format)
		}
	}
	for i := range t.Columns {
		if m, ok := byName[t.Columns[i].Name]; ok {
			t.Columns[i].Label, t.Columns[i].Format = m.label, m.format
		}
	}
}
