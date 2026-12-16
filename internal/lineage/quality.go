// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package lineage

import "sort"

// maxUpstreamFlags caps the sources listed on one node.
const maxUpstreamFlags = 20

// propagate flags everything downstream of a deprecated or stale object, so
// that content built on it says so. servedStale are nodes served by a stale
// extract: they become stale themselves. Direct flags (the object's own) are
// not repeated in its upstream lists.
func (g *Graph) propagate(servedStale []string) {
	for _, id := range servedStale {
		n := g.nodes[id]
		if n.Quality == nil {
			n.Quality = &Quality{}
		}
		if !n.Quality.Stale {
			n.Quality.Stale, n.Quality.StaleReason = true, StaleSource
		}
	}
	ids := make([]string, 0, len(g.nodes))
	for id := range g.nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, root := range ids {
		q := g.nodes[root].Quality
		if q == nil || (!q.Deprecated && !q.Stale) {
			continue
		}
		// The data source's own schema staleness does not spread: it says
		// when the catalogue synced, not that queries return old data.
		if g.nodes[root].Kind == KindDataSource {
			continue
		}
		for id := range g.walk(root, g.out, Unlimited, true) {
			n := g.nodes[id]
			if n.Quality == nil {
				n.Quality = &Quality{}
			}
			if q.Deprecated && len(n.Quality.DeprecatedUpstream) < maxUpstreamFlags {
				n.Quality.DeprecatedUpstream = append(n.Quality.DeprecatedUpstream, root)
			}
			if q.Stale && len(n.Quality.StaleUpstream) < maxUpstreamFlags {
				n.Quality.StaleUpstream = append(n.Quality.StaleUpstream, root)
			}
		}
	}
}

// Flags summarises what is wrong with an object, for lists and search.
type Flags struct {
	Deprecated         bool `json:"deprecated"`
	Stale              bool `json:"stale"`
	DeprecatedUpstream int  `json:"deprecatedUpstream"`
	StaleUpstream      int  `json:"staleUpstream"`
}

// FlagsOf returns the flags of a node, and false when it is not in the graph.
func (g *Graph) FlagsOf(id string) (Flags, bool) {
	n, ok := g.nodes[id]
	if !ok {
		return Flags{}, false
	}
	var f Flags
	if q := n.Quality; q != nil {
		f = Flags{Deprecated: q.Deprecated, Stale: q.Stale, DeprecatedUpstream: len(q.DeprecatedUpstream), StaleUpstream: len(q.StaleUpstream)}
	}
	return f, true
}
