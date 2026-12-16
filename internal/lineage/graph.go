// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package lineage

import (
	"sort"
	"strings"
	"time"
)

// Kind is the type of a node.
type Kind string

// Node kinds, from the sources of data to what consumes it.
const (
	KindDataSource   Kind = "datasource"
	KindTable        Kind = "table"
	KindColumn       Kind = "column"
	KindModel        Kind = "model"
	KindDimension    Kind = "dimension"
	KindMeasure      Kind = "measure"
	KindMetric       Kind = "metric"
	KindQuestion     Kind = "question"
	KindDashboard    Kind = "dashboard"
	KindExtract      Kind = "extract"
	KindAlert        Kind = "alert"
	KindSubscription Kind = "subscription"
)

// Kinds lists every node kind in display order (upstream first).
var Kinds = []Kind{
	KindDataSource, KindTable, KindColumn, KindModel, KindDimension, KindMeasure, KindMetric,
	KindQuestion, KindDashboard, KindExtract, KindAlert, KindSubscription,
}

// Valid reports whether k is a known kind.
func (k Kind) Valid() bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

// Confidence says how an edge was found.
type Confidence string

// Confidence values.
const (
	// Exact edges come from structured definitions.
	Exact Confidence = "exact"
	// BestEffort edges come from parsing saved SQL and may be incomplete or
	// wrong; their Score says how sure the parser is.
	BestEffort Confidence = "best_effort"
)

// Edge relations.
const (
	RelContains = "contains" // data source to table, table to column
	RelReads    = "reads"    // table or model feeds a model, question or extract
	RelDefines  = "defines"  // model to its dimensions, measures and metrics
	RelDerives  = "derives"  // column or field feeds a field
	RelJoins    = "joins"    // joined model feeds a model
	RelUses     = "uses"     // field or model feeds a question
	RelCard     = "card"     // question feeds a dashboard
	RelFilter   = "filter"   // field feeds a dashboard filter
	RelTarget   = "target"   // question or dashboard feeds an alert or subscription
	RelExtracts = "extracts" // source feeds an extract
	RelRuns     = "runs_on"  // data source feeds a SQL question
)

// Node is one object in the graph.
type Node struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
	// Ref is the ID of the object itself when it has a page (a model,
	// question, dashboard, extract, data source, alert or subscription).
	Ref string `json:"ref,omitempty"`
	// Owner is the ID of the user who owns the object (who made a question or
	// dashboard, who set up an alert or subscription), when known.
	Owner string `json:"owner,omitempty"`
	// Quality holds trust signals; nil when there is nothing to say.
	Quality *Quality `json:"quality,omitempty"`
	// Detail adds context, for example the model of a field or the data
	// source of a table.
	Detail string `json:"detail,omitempty"`
}

// Stale reasons.
const (
	// StaleFailing: the last refresh failed or kept failing.
	StaleFailing = "failing"
	// StaleOverdue: the data is older than the extract's maximum staleness.
	StaleOverdue = "overdue"
	// StaleNever: nothing has been loaded yet.
	StaleNever = "never_loaded"
	// StaleSchema: the schema catalogue has not synced recently.
	StaleSchema = "schema_sync"
	// StaleSource: the object is served from a stale extract.
	StaleSource = "served_by_stale_extract"
)

// Quality is what to trust about an object.
type Quality struct {
	Certified   bool       `json:"certified,omitempty"`
	Deprecated  bool       `json:"deprecated,omitempty"`
	Stale       bool       `json:"stale,omitempty"`
	StaleReason string     `json:"staleReason,omitempty"`
	ChangedAt   *time.Time `json:"changedAt,omitempty"`
	RefreshedAt *time.Time `json:"refreshedAt,omitempty"`
	// Contact is the owner named in a model definition (free text).
	Contact string `json:"contact,omitempty"`
	// DeprecatedUpstream and StaleUpstream list the nearest sources, as node
	// IDs, that are deprecated or stale and that this object is built on.
	DeprecatedUpstream []string `json:"deprecatedUpstream,omitempty"`
	StaleUpstream      []string `json:"staleUpstream,omitempty"`
}

// Edge says that From feeds To: a change to From can affect To.
type Edge struct {
	From       string     `json:"from"`
	To         string     `json:"to"`
	Relation   string     `json:"relation"`
	Confidence Confidence `json:"confidence"`
	// Score is 1 for exact edges and the parser's confidence for best-effort
	// edges.
	Score float64 `json:"score"`
}

// Graph is a directed graph of nodes. Build one with Build.
type Graph struct {
	nodes map[string]*Node
	edges []Edge
	out   map[string][]int
	in    map[string][]int
	seen  map[edgeKey]int
}

type edgeKey struct{ from, to, rel string }

func newGraph() *Graph {
	return &Graph{
		nodes: map[string]*Node{}, out: map[string][]int{}, in: map[string][]int{},
		seen: map[edgeKey]int{},
	}
}

func (g *Graph) addNode(n Node) {
	if _, ok := g.nodes[n.ID]; !ok {
		g.nodes[n.ID] = &n
	}
}

func (g *Graph) has(id string) bool { _, ok := g.nodes[id]; return ok }

// addEdge adds from -> to when both nodes exist. A repeated edge keeps the
// higher score.
func (g *Graph) addEdge(from, to, rel string, conf Confidence, score float64) {
	if from == to || !g.has(from) || !g.has(to) {
		return
	}
	k := edgeKey{from, to, rel}
	if i, ok := g.seen[k]; ok {
		if score > g.edges[i].Score {
			g.edges[i].Score, g.edges[i].Confidence = score, conf
		}
		return
	}
	g.seen[k] = len(g.edges)
	g.edges = append(g.edges, Edge{From: from, To: to, Relation: rel, Confidence: conf, Score: score})
	i := len(g.edges) - 1
	g.out[from] = append(g.out[from], i)
	g.in[to] = append(g.in[to], i)
}

// Node returns a node by ID.
func (g *Graph) Node(id string) (Node, bool) {
	n, ok := g.nodes[id]
	if !ok {
		return Node{}, false
	}
	return *n, true
}

// Len returns the number of nodes and edges.
func (g *Graph) Len() (nodes, edges int) { return len(g.nodes), len(g.edges) }

// View is a set of nodes and the edges between them.
type View struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	// Truncated is set when the view was cut at MaxNodes.
	Truncated bool `json:"truncated"`
}

// Limits.
const (
	// MaxNodes caps the size of a view.
	MaxNodes = 1500
	// Unlimited as a depth walks the whole graph.
	Unlimited = -1
)

func kindRank(k Kind) int {
	for i, x := range Kinds {
		if x == k {
			return i
		}
	}
	return len(Kinds)
}

func (g *Graph) view(ids map[string]bool) View {
	nodes := make([]Node, 0, len(ids))
	for id := range ids {
		nodes = append(nodes, *g.nodes[id])
	}
	sort.Slice(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if ra, rb := kindRank(a.Kind), kindRank(b.Kind); ra != rb {
			return ra < rb
		}
		if la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name); la != lb {
			return la < lb
		}
		return a.ID < b.ID
	})
	v := View{}
	if len(nodes) > MaxNodes {
		nodes, v.Truncated = nodes[:MaxNodes], true
		ids = map[string]bool{}
		for _, n := range nodes {
			ids[n.ID] = true
		}
	}
	v.Nodes = nodes
	v.Edges = []Edge{}
	for _, e := range g.edges {
		if ids[e.From] && ids[e.To] {
			v.Edges = append(v.Edges, e)
		}
	}
	sort.Slice(v.Edges, func(i, j int) bool {
		a, b := v.Edges[i], v.Edges[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.To != b.To {
			return a.To < b.To
		}
		return a.Relation < b.Relation
	})
	return v
}

// Overview returns the whole graph without column nodes, which are shown
// when focusing on an object.
func (g *Graph) Overview() View {
	ids := map[string]bool{}
	for id, n := range g.nodes {
		if n.Kind != KindColumn {
			ids[id] = true
		}
	}
	return g.view(ids)
}

// Around returns focus, what it depends on up to up steps away and what
// depends on it down steps away (Unlimited for no limit). It reports false
// when focus is not in the graph.
func (g *Graph) Around(focus string, up, down int) (View, bool) {
	if !g.has(focus) {
		return View{}, false
	}
	ids := map[string]bool{focus: true}
	for id := range g.walk(focus, g.in, up, false) {
		ids[id] = true
	}
	for id := range g.walk(focus, g.out, down, true) {
		ids[id] = true
	}
	return g.view(ids), true
}

// walk returns the nodes reachable from start through adj within depth steps
// with their distance.
func (g *Graph) walk(start string, adj map[string][]int, depth int, forward bool) map[string]int {
	dist := map[string]int{}
	queue := []string{start}
	seen := map[string]bool{start: true}
	for d := 0; len(queue) > 0 && (depth == Unlimited || d < depth); d++ {
		var next []string
		for _, id := range queue {
			for _, i := range adj[id] {
				e := g.edges[i]
				n := e.From
				if forward {
					n = e.To
				}
				if !seen[n] {
					seen[n] = true
					dist[n] = d + 1
					next = append(next, n)
				}
			}
		}
		queue = next
	}
	return dist
}

// Affected is one object a change can reach.
type Affected struct {
	Node Node `json:"node"`
	// Distance is the number of steps from the changed object.
	Distance int `json:"distance"`
	// Confidence is Exact when some path to it is exact throughout and
	// BestEffort when every path crosses a best-effort edge.
	Confidence Confidence `json:"confidence"`
	// Score is the highest product of edge scores over the shortest paths.
	Score float64 `json:"score"`
}

// Impact is what depends, directly or not, on an object.
type Impact struct {
	Root     Node       `json:"root"`
	Affected []Affected `json:"affected"`
	// Counts is the number of affected objects per kind.
	Counts map[Kind]int `json:"counts"`
}

// ImpactOf lists everything downstream of id, nearest first. It reports false
// when id is not in the graph.
func (g *Graph) ImpactOf(id string) (Impact, bool) {
	root, ok := g.nodes[id]
	if !ok {
		return Impact{}, false
	}
	score := map[string]float64{id: 1}
	dist := map[string]int{id: 0}
	queue := []string{id}
	for len(queue) > 0 {
		var next []string
		for _, cur := range queue {
			for _, i := range g.out[cur] {
				e := g.edges[i]
				s := score[cur] * e.Score
				d, seen := dist[e.To]
				switch {
				case !seen:
					dist[e.To], score[e.To] = dist[cur]+1, s
					next = append(next, e.To)
				case d == dist[cur]+1 && s > score[e.To]:
					score[e.To] = s
				}
			}
		}
		queue = next
	}
	out := Impact{Root: *root, Affected: []Affected{}, Counts: map[Kind]int{}}
	for nid, d := range dist {
		if nid == id {
			continue
		}
		n := g.nodes[nid]
		conf := Exact
		if score[nid] < 1 {
			conf = BestEffort
		}
		out.Affected = append(out.Affected, Affected{Node: *n, Distance: d, Confidence: conf, Score: round2(score[nid])})
		out.Counts[n.Kind]++
	}
	sort.Slice(out.Affected, func(i, j int) bool {
		a, b := out.Affected[i], out.Affected[j]
		if a.Distance != b.Distance {
			return a.Distance < b.Distance
		}
		if ra, rb := kindRank(a.Node.Kind), kindRank(b.Node.Kind); ra != rb {
			return ra < rb
		}
		return strings.ToLower(a.Node.Name) < strings.ToLower(b.Node.Name)
	})
	return out, true
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }
