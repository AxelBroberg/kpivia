// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package lineage

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Inputs are the objects a graph is built from. The caller passes only what
// the viewer may see.
type Inputs struct {
	DataSources []DataSource
	Models      []Model
	Questions   []Content
	Dashboards  []Content
	Extracts    []Extract
	Alerts      []Scheduled
	// Subscriptions are report subscriptions.
	Subscriptions []Scheduled
}

// DataSource is a data source.
type DataSource struct {
	ID   string
	Name string
	// SchemaStale is set when the schema catalogue has not synced recently;
	// SchemaSyncedAt is the last successful sync, if any.
	SchemaStale    bool
	SchemaSyncedAt *time.Time
}

// Model is a semantic model.
type Model struct {
	ID    string
	Model *semantic.Model
	// UpdatedAt is when the definition last changed.
	UpdatedAt time.Time
}

// Content is a saved question or dashboard with its stored definition.
type Content struct {
	ID   string
	Name string
	// Owner is the user who made it, when known.
	Owner string
	// UpdatedAt is when it last changed.
	UpdatedAt  time.Time
	Definition json.RawMessage
}

// Extract is an extract definition.
type Extract struct {
	ID           string
	Name         string
	DataSourceID string
	// SourceKind is "table" or "model".
	SourceKind   string
	SourceSchema string
	SourceTable  string
	ModelID      string
	Columns      []string
	// RefreshedAt is when the serving generation was loaded; nil when none.
	RefreshedAt *time.Time
	// Stale is empty when the data is fresh, else one of the Stale*
	// reasons the caller worked out (failing, overdue, never loaded).
	Stale string
	// Serving is set when queries are answered from this extract (the mode of
	// its model or data source is extract or auto).
	Serving bool
}

// Scheduled is an alert or a report subscription on a question or dashboard.
type Scheduled struct {
	ID   string
	Name string
	// Owner is the user who set it up.
	Owner      string
	TargetKind string
	TargetID   string
}

// NodeID returns the ID of the node for the object of a kind with the given
// ID, as used in API paths and queries.
func NodeID(k Kind, id string) string { return string(k) + ":" + id }

var colRef = regexp.MustCompile(`\$\{([^}]+)\}`)

type fieldIndex map[string]string // name -> node ID

// Build computes the graph.
func Build(in Inputs) *Graph {
	b := &builder{
		g: newGraph(), dsByName: map[string]string{}, modelByName: map[string]string{},
		modelByID: map[string]*semantic.Model{}, fields: map[string]fieldIndex{},
		tables: map[string][]string{}, segments: map[string]map[string][]string{},
	}
	for _, d := range in.DataSources {
		id := NodeID(KindDataSource, d.ID)
		n := Node{ID: id, Kind: KindDataSource, Name: d.Name, Ref: d.ID}
		if d.SchemaStale || d.SchemaSyncedAt != nil {
			n.Quality = &Quality{Stale: d.SchemaStale, RefreshedAt: d.SchemaSyncedAt}
			if d.SchemaStale {
				n.Quality.StaleReason = StaleSchema
			}
		}
		b.g.addNode(n)
		b.dsByName[d.Name] = d.ID
	}
	for _, m := range in.Models {
		if m.Model != nil {
			b.addModel(m)
		}
	}
	for _, m := range in.Models {
		if m.Model != nil {
			b.addModelEdges(m)
		}
	}
	for _, e := range in.Extracts {
		b.addExtract(e)
	}
	for _, q := range in.Questions {
		b.addQuestion(q)
	}
	for _, d := range in.Dashboards {
		b.addDashboard(d)
	}
	b.addScheduled(in.Alerts, KindAlert)
	b.addScheduled(in.Subscriptions, KindSubscription)
	b.g.propagate(b.sources)
	return b.g
}

type builder struct {
	g           *Graph
	dsByName    map[string]string
	modelByName map[string]string // model name -> model node ID
	modelByID   map[string]*semantic.Model
	fields      map[string]fieldIndex // model node ID -> field name -> node ID
	// tables lists table nodes per data source ID, to resolve parsed names.
	tables map[string][]string
	// segments maps model node ID -> segment name -> dimension node IDs.
	segments map[string]map[string][]string
	// sources are nodes served by a stale extract.
	sources []string
}

func tableKey(dsID, schema, name string) string {
	return NodeID(KindTable, dsID+":"+strings.ToLower(schema)+"."+strings.ToLower(name))
}

func (b *builder) addTable(dsID, schema, name string) string {
	id := tableKey(dsID, schema, name)
	if !b.g.has(id) {
		label := name
		if schema != "" {
			label = schema + "." + name
		}
		b.g.addNode(Node{ID: id, Kind: KindTable, Name: label, Detail: dsID})
		b.tables[dsID] = append(b.tables[dsID], id)
		b.g.addEdge(NodeID(KindDataSource, dsID), id, RelContains, Exact, 1)
	}
	return id
}

func (b *builder) addColumn(tableID, col string) string {
	id := NodeID(KindColumn, strings.TrimPrefix(tableID, string(KindTable)+":")+"#"+strings.ToLower(col))
	if !b.g.has(id) {
		b.g.addNode(Node{ID: id, Kind: KindColumn, Name: col, Detail: b.g.nodes[tableID].Name})
		b.g.addEdge(tableID, id, RelContains, Exact, 1)
	}
	return id
}

func (b *builder) addModel(m Model) {
	mid := NodeID(KindModel, m.ID)
	name := m.Model.Label
	if name == "" {
		name = m.Model.Name
	}
	q := &Quality{Certified: m.Model.Certified, Deprecated: m.Model.Deprecated, Contact: m.Model.Owner}
	if !m.UpdatedAt.IsZero() {
		t := m.UpdatedAt
		q.ChangedAt = &t
	}
	b.g.addNode(Node{ID: mid, Kind: KindModel, Name: name, Ref: m.ID, Detail: m.Model.Name, Quality: q})
	b.modelByName[m.Model.Name] = mid
	b.modelByID[m.ID] = m.Model
	idx := fieldIndex{}
	b.fields[mid] = idx
	add := func(kind Kind, fname, label string, deprecated bool) {
		if label == "" {
			label = fname
		}
		id := NodeID(kind, m.ID+"."+fname)
		fq := &Quality{Certified: m.Model.Certified, Deprecated: deprecated || m.Model.Deprecated, ChangedAt: q.ChangedAt}
		b.g.addNode(Node{ID: id, Kind: kind, Name: label, Ref: m.ID, Detail: m.Model.Name + "." + fname, Quality: fq})
		idx[fname] = id
		b.g.addEdge(mid, id, RelDefines, Exact, 1)
	}
	for _, d := range m.Model.Dimensions {
		add(KindDimension, d.Name, d.Label, d.Deprecated)
	}
	for _, x := range m.Model.Measures {
		add(KindMeasure, x.Name, x.Label, x.Deprecated)
	}
	for _, x := range m.Model.Metrics {
		add(KindMetric, x.Name, x.Label, x.Deprecated)
	}
}

// resolve finds a field by a local ("revenue") or qualified
// ("customers.revenue") name relative to a model.
func (b *builder) resolve(modelID, ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if model, field, ok := strings.Cut(ref, "."); ok {
		if mid, found := b.modelByName[model]; found {
			id, ok := b.fields[mid][field]
			return id, ok
		}
		return "", false
	}
	id, ok := b.fields[modelID][ref]
	return id, ok
}

func (b *builder) addModelEdges(m Model) {
	mid := NodeID(KindModel, m.ID)
	mod := m.Model
	dsID, hasDS := b.dsByName[mod.DataSource]
	var table string
	if hasDS {
		switch {
		case mod.Table != nil:
			table = b.addTable(dsID, mod.Table.Schema, mod.Table.Name)
			b.g.addEdge(table, mid, RelReads, Exact, 1)
		case mod.SQL != "":
			refs, score := ParseSQLTables(mod.SQL)
			for _, t := range b.resolveTables(dsID, refs) {
				b.g.addEdge(t.id, mid, RelReads, BestEffort, score*t.factor)
			}
			b.g.addEdge(NodeID(KindDataSource, dsID), mid, RelRuns, Exact, 1)
		}
	}
	col := func(name string) string {
		if table == "" || name == "" {
			return ""
		}
		return b.addColumn(table, name)
	}
	cols := func(from, expr string) {
		for _, mt := range colRef.FindAllStringSubmatch(expr, -1) {
			if c := col(mt[1]); c != "" {
				b.g.addEdge(c, from, RelDerives, Exact, 1)
			}
		}
	}
	for _, j := range mod.Joins {
		if other, ok := b.modelByName[j.Model]; ok {
			b.g.addEdge(other, mid, RelJoins, Exact, 1)
		}
		for _, k := range j.On {
			_ = col(k.From) // keys of this side are part of the model's reads
		}
	}
	for _, d := range mod.Dimensions {
		id := b.fields[mid][d.Name]
		switch {
		case d.Expr != "":
			cols(id, d.Expr)
		case d.Column != "":
			if c := col(d.Column); c != "" {
				b.g.addEdge(c, id, RelDerives, Exact, 1)
			}
		default:
			if c := col(d.Name); c != "" {
				b.g.addEdge(c, id, RelDerives, Exact, 1)
			}
		}
	}
	for _, x := range mod.Measures {
		id := b.fields[mid][x.Name]
		if x.Column != "" {
			if c := col(x.Column); c != "" {
				b.g.addEdge(c, id, RelDerives, Exact, 1)
			}
		}
		cols(id, x.Expr)
		for _, f := range x.Filters {
			if dim, ok := b.resolve(mid, f.Dimension); ok {
				b.g.addEdge(dim, id, RelDerives, Exact, 1)
			}
		}
	}
	for _, s := range mod.Segments {
		if b.segments[mid] == nil {
			b.segments[mid] = map[string][]string{}
		}
		for _, f := range s.Filters {
			if dim, ok := b.resolve(mid, f.Dimension); ok {
				b.segments[mid][s.Name] = append(b.segments[mid][s.Name], dim)
			}
		}
	}
	for _, x := range mod.Metrics {
		id := b.fields[mid][x.Name]
		for _, ref := range []string{x.Numerator, x.Denominator, x.Measure, x.TimeDimension} {
			if ref == "" {
				continue
			}
			if src, ok := b.resolve(mid, ref); ok {
				b.g.addEdge(src, id, RelDerives, Exact, 1)
			}
		}
		for _, mt := range colRef.FindAllStringSubmatch(x.Expr, -1) {
			if src, ok := b.resolve(mid, mt[1]); ok {
				b.g.addEdge(src, id, RelDerives, Exact, 1)
			}
		}
	}
}

type resolvedTable struct {
	id     string
	factor float64
}

// resolveTables maps parsed names onto table nodes of a data source. A name
// without a schema that matches tables in several schemas links to all of
// them at a lower score; a name that matches nothing becomes a new table.
func (b *builder) resolveTables(dsID string, refs []TableRef) []resolvedTable {
	var out []resolvedTable
	for _, r := range refs {
		var hits []string
		for _, id := range b.tables[dsID] {
			n := b.g.nodes[id]
			schema, name, _ := splitTableLabel(n.Name)
			if strings.EqualFold(name, r.Name) && (r.Schema == "" || strings.EqualFold(schema, r.Schema)) {
				hits = append(hits, id)
			}
		}
		switch {
		case len(hits) == 0:
			out = append(out, resolvedTable{b.addTable(dsID, r.Schema, r.Name), 1})
		case len(hits) == 1:
			out = append(out, resolvedTable{hits[0], 1})
		default:
			for _, h := range hits {
				out = append(out, resolvedTable{h, 0.7})
			}
		}
	}
	return out
}

func splitTableLabel(label string) (schema, name string, hasSchema bool) {
	if s, n, ok := strings.Cut(label, "."); ok {
		return s, n, true
	}
	return "", label, false
}

func (b *builder) addExtract(e Extract) {
	id := NodeID(KindExtract, e.ID)
	b.g.addNode(Node{ID: id, Kind: KindExtract, Name: e.Name, Ref: e.ID,
		Quality: &Quality{Stale: e.Stale != "", StaleReason: e.Stale, RefreshedAt: e.RefreshedAt}})
	// A stale extract that serves queries makes its source, and everything
	// built on it, stale too.
	markSource := func(src string) {
		if e.Stale != "" && e.Serving && b.g.has(src) {
			b.sources = append(b.sources, src)
		}
	}
	switch e.SourceKind {
	case "model":
		b.g.addEdge(NodeID(KindModel, e.ModelID), id, RelExtracts, Exact, 1)
		markSource(NodeID(KindModel, e.ModelID))
	case "table":
		if !b.g.has(NodeID(KindDataSource, e.DataSourceID)) {
			return
		}
		t := b.addTable(e.DataSourceID, e.SourceSchema, e.SourceTable)
		b.g.addEdge(t, id, RelExtracts, Exact, 1)
		markSource(t)
		for _, c := range e.Columns {
			b.g.addEdge(b.addColumn(t, c), id, RelExtracts, Exact, 1)
		}
	}
}

type questionDef struct {
	Kind         string `json:"kind"`
	DataSourceID string `json:"dataSourceId"`
	SQL          string `json:"sql"`
	ModelID      string `json:"modelId"`
	Query        struct {
		Measures   []string `json:"measures"`
		Dimensions []struct {
			Field string `json:"field"`
		} `json:"dimensions"`
		Filters  []lineageFilter `json:"filters"`
		Where    *lineageFilter  `json:"where"`
		Segments []string        `json:"segments"`
		Sort     []struct {
			Field string `json:"field"`
		} `json:"sort"`
	} `json:"query"`
}

// lineageFilter is a filter of a stored query: a condition on a field, or a
// group with members.
type lineageFilter struct {
	Field   string          `json:"field"`
	Filters []lineageFilter `json:"filters"`
}

func (b *builder) addQuestion(q Content) {
	id := NodeID(KindQuestion, q.ID)
	b.g.addNode(Node{ID: id, Kind: KindQuestion, Name: q.Name, Ref: q.ID, Owner: q.Owner, Quality: changed(q.UpdatedAt)})
	var d questionDef
	if json.Unmarshal(q.Definition, &d) != nil {
		return
	}
	switch d.Kind {
	case "sql":
		dsNode := NodeID(KindDataSource, d.DataSourceID)
		b.g.addEdge(dsNode, id, RelRuns, Exact, 1)
		if !b.g.has(dsNode) {
			return
		}
		refs, score := ParseSQLTables(d.SQL)
		for _, t := range b.resolveTables(d.DataSourceID, refs) {
			b.g.addEdge(t.id, id, RelReads, BestEffort, score*t.factor)
		}
	case "semantic":
		mid := NodeID(KindModel, d.ModelID)
		used := 0
		use := func(ref string) {
			ref = strings.TrimSpace(ref)
			if f, ok := b.resolve(mid, ref); ok {
				b.g.addEdge(f, id, RelUses, Exact, 1)
				used++
			}
		}
		for _, m := range d.Query.Measures {
			use(m)
		}
		for _, x := range d.Query.Dimensions {
			use(x.Field)
		}
		var walk func(f lineageFilter, depth int)
		walk = func(f lineageFilter, depth int) {
			if depth > 16 {
				return
			}
			for _, k := range f.Filters {
				walk(k, depth+1)
			}
			if f.Field != "" {
				use(f.Field)
			}
		}
		for _, x := range d.Query.Filters {
			walk(x, 1)
		}
		if d.Query.Where != nil {
			walk(*d.Query.Where, 1)
		}
		for _, x := range d.Query.Sort {
			use(x.Field)
		}
		for _, s := range d.Query.Segments {
			name := s
			segModel := mid
			if m, n, ok := strings.Cut(s, "."); ok {
				if x, found := b.modelByName[m]; found {
					segModel, name = x, n
				}
			}
			for _, dim := range b.segments[segModel][name] {
				b.g.addEdge(dim, id, RelUses, Exact, 1)
				used++
			}
		}
		if used == 0 {
			b.g.addEdge(mid, id, RelUses, Exact, 1)
		}
	}
}

type dashboardDef struct {
	Cards []struct {
		Type       string `json:"type"`
		QuestionID string `json:"questionId"`
	} `json:"cards"`
	Filters []struct {
		Mappings []struct {
			ModelID string `json:"modelId"`
			Field   string `json:"field"`
		} `json:"mappings"`
	} `json:"filters"`
}

func (b *builder) addDashboard(c Content) {
	id := NodeID(KindDashboard, c.ID)
	b.g.addNode(Node{ID: id, Kind: KindDashboard, Name: c.Name, Ref: c.ID, Owner: c.Owner, Quality: changed(c.UpdatedAt)})
	var d dashboardDef
	if json.Unmarshal(c.Definition, &d) != nil {
		return
	}
	for _, card := range d.Cards {
		if card.Type == "question" {
			b.g.addEdge(NodeID(KindQuestion, card.QuestionID), id, RelCard, Exact, 1)
		}
	}
	for _, f := range d.Filters {
		for _, m := range f.Mappings {
			if field, ok := b.resolve(NodeID(KindModel, m.ModelID), m.Field); ok {
				b.g.addEdge(field, id, RelFilter, Exact, 1)
			}
		}
	}
}

func (b *builder) addScheduled(list []Scheduled, kind Kind) {
	for _, s := range list {
		target := NodeID(Kind(s.TargetKind), s.TargetID)
		if !b.g.has(target) {
			continue // the viewer cannot see the target; hide the object too
		}
		id := NodeID(kind, s.ID)
		b.g.addNode(Node{ID: id, Kind: kind, Name: s.Name, Ref: s.ID, Owner: s.Owner})
		b.g.addEdge(target, id, RelTarget, Exact, 1)
	}
}

func changed(t time.Time) *Quality {
	if t.IsZero() {
		return nil
	}
	return &Quality{ChangedAt: &t}
}
