// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package lineage

import (
	"encoding/json"
	"sort"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Change kinds.
const (
	// ChangeRemoved: the field no longer exists.
	ChangeRemoved = "removed"
	// ChangeChanged: the field's meaning changed (column, expression,
	// aggregation, type, filters, references).
	ChangeChanged = "changed"
	// ChangeSource: the model reads something else (table, SQL, data
	// source, joins), which can change every field.
	ChangeSource = "source_changed"
)

// FieldChange is one breaking difference between two versions of a model.
type FieldChange struct {
	// Node is the node of the changed field, or of the model for ChangeSource.
	Node   string `json:"node"`
	Kind   Kind   `json:"kind"`
	Name   string `json:"name"`
	Change string `json:"change"`
}

// DiffModel lists the breaking differences between the stored model and a
// proposed one: removed fields, fields whose meaning changed and a changed
// source. Labels, descriptions, formats, hiding and tags are not breaking;
// added fields are not either. A rename shows as a removal. modelID is the
// stored model's ID, which the node IDs are built from.
func DiffModel(modelID string, old, next *semantic.Model) []FieldChange {
	var out []FieldChange
	if old == nil || next == nil {
		return out
	}
	if sig(sourceOf(old)) != sig(sourceOf(next)) {
		out = append(out, FieldChange{Node: NodeID(KindModel, modelID), Kind: KindModel, Name: old.Name, Change: ChangeSource})
	}
	add := func(kind Kind, name string, change string) {
		out = append(out, FieldChange{Node: NodeID(kind, modelID+"."+name), Kind: kind, Name: name, Change: change})
	}
	dims := map[string]*semantic.Dimension{}
	for _, d := range next.Dimensions {
		dims[d.Name] = d
	}
	for _, d := range old.Dimensions {
		n, ok := dims[d.Name]
		switch {
		case !ok:
			add(KindDimension, d.Name, ChangeRemoved)
		case sig(dimensionCore(d)) != sig(dimensionCore(n)):
			add(KindDimension, d.Name, ChangeChanged)
		}
	}
	measures := map[string]*semantic.Measure{}
	for _, m := range next.Measures {
		measures[m.Name] = m
	}
	for _, m := range old.Measures {
		n, ok := measures[m.Name]
		switch {
		case !ok:
			add(KindMeasure, m.Name, ChangeRemoved)
		case sig(measureCore(m)) != sig(measureCore(n)):
			add(KindMeasure, m.Name, ChangeChanged)
		}
	}
	metrics := map[string]*semantic.Metric{}
	for _, m := range next.Metrics {
		metrics[m.Name] = m
	}
	for _, m := range old.Metrics {
		n, ok := metrics[m.Name]
		switch {
		case !ok:
			add(KindMetric, m.Name, ChangeRemoved)
		case sig(metricCore(m)) != sig(metricCore(n)):
			add(KindMetric, m.Name, ChangeChanged)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Node < out[j].Node })
	return out
}

func sig(v any) string { b, _ := json.Marshal(v); return string(b) }

type source struct {
	DataSource string
	Table      *semantic.TableRef
	SQL        string
	Joins      []*semantic.Join
}

func sourceOf(m *semantic.Model) source {
	return source{DataSource: m.DataSource, Table: m.Table, SQL: m.SQL, Joins: m.Joins}
}

// The *Core functions copy a field without its cosmetic properties.
func dimensionCore(d *semantic.Dimension) semantic.Dimension {
	c := *d
	c.Label, c.Description, c.Format, c.Hidden, c.Deprecated, c.TimeGrains = "", "", "", false, false, nil
	return c
}

func measureCore(m *semantic.Measure) semantic.Measure {
	c := *m
	c.Label, c.Description, c.Format, c.Hidden, c.Deprecated = "", "", "", false, false
	return c
}

func metricCore(m *semantic.Metric) semantic.Metric {
	c := *m
	c.Label, c.Description, c.Format, c.Hidden, c.Deprecated = "", "", "", false, false
	return c
}

// Preview is what a change would affect.
type Preview struct {
	Changes  []FieldChange `json:"changes"`
	Affected []Affected    `json:"affected"`
}

// PreviewChanges finds everything downstream of the changed fields, nearest
// first, each object once. A change that touches a field whose node is not in
// the graph is ignored.
func (g *Graph) PreviewChanges(changes []FieldChange) Preview {
	p := Preview{Changes: changes, Affected: []Affected{}}
	best := map[string]Affected{}
	for _, c := range changes {
		imp, ok := g.ImpactOf(c.Node)
		if !ok {
			continue
		}
		for _, a := range imp.Affected {
			if cur, seen := best[a.Node.ID]; !seen || a.Distance < cur.Distance || (a.Distance == cur.Distance && a.Score > cur.Score) {
				best[a.Node.ID] = a
			}
		}
	}
	// Fields of the changed model itself are not "affected content".
	for _, a := range best {
		p.Affected = append(p.Affected, a)
	}
	sort.Slice(p.Affected, func(i, j int) bool {
		a, b := p.Affected[i], p.Affected[j]
		if a.Distance != b.Distance {
			return a.Distance < b.Distance
		}
		return a.Node.ID < b.Node.ID
	})
	return p
}
