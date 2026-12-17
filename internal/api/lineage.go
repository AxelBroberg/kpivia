// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/lineage"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

var errNoLineage = clientError(http.StatusServiceUnavailable, "Lineage needs the metadata database.")

// permissionChecker is implemented by *authz.Authorizer; it answers without
// auditing a denial, which suits choosing what to include in a response.
type permissionChecker interface {
	Has(ctx context.Context, p authz.Permission) (bool, error)
}

// has reports whether the caller holds p. Without an Authorizer that can
// answer, nothing is held.
func (s *Server) has(ctx context.Context, p authz.Permission) (bool, error) {
	if c, ok := s.deps.Authz.(permissionChecker); ok {
		return c.Has(ctx, p)
	}
	return false, nil
}

// lineageInputs loads what the caller may see. Each source is gated by the
// permission and per-object access that guard it elsewhere (data source
// grants, collection and item grants, the query.builder permission for
// semantic models, extracts.read, ownership of schedules), so the graph is
// built only from objects the caller could open anyway.
func (s *Server) lineageInputs(ctx context.Context) (lineage.Inputs, error) {
	var in lineage.Inputs
	if s.deps.Content == nil {
		return in, errNoLineage
	}
	// Data sources: the same filter as ListDataSources.
	if s.deps.DataSources != nil {
		if ok, err := s.has(ctx, authz.DataSourcesRead); err != nil {
			return in, err
		} else if ok {
			list, err := s.deps.DataSources.List(ctx)
			if err != nil {
				return in, err
			}
			ids := make([]uuid.UUID, len(list))
			for i, d := range list {
				ids[i] = d.ID
			}
			visible, err := s.checker().Filter(ctx, authz.LevelView, dataSourceResource, ids)
			if err != nil {
				return in, err
			}
			allowed := make(map[uuid.UUID]bool, len(visible))
			for _, id := range visible {
				allowed[id] = true
			}
			for _, d := range list {
				if allowed[d.ID] {
					in.DataSources = append(in.DataSources, s.lineageDataSource(ctx, d.ID, d.Name))
				}
			}
		}
	}
	// Semantic models are offered to query builders only (ListSemanticModels).
	if s.deps.Semantic != nil {
		if ok, err := s.has(ctx, authz.QueryBuilder); err != nil {
			return in, err
		} else if ok {
			ms, err := s.deps.Semantic.List(ctx)
			if err != nil {
				return in, err
			}
			for _, m := range ms {
				in.Models = append(in.Models, lineage.Model{ID: m.ID.String(), Model: m.Model, UpdatedAt: m.UpdatedAt})
			}
		}
	}
	items, err := s.deps.Content.ListViewableDefinitions(ctx, content.KindQuestion, content.KindDashboard)
	if err != nil {
		return in, err
	}
	for _, it := range items {
		c := lineage.Content{ID: it.ID.String(), Name: it.Name, Definition: it.Definition, Owner: ownerID(it.CreatedBy), UpdatedAt: it.UpdatedAt}
		if it.Kind == content.KindDashboard {
			in.Dashboards = append(in.Dashboards, c)
		} else {
			in.Questions = append(in.Questions, c)
		}
	}
	if s.deps.Extracts != nil {
		if ok, err := s.has(ctx, authz.ExtractsRead); err != nil {
			return in, err
		} else if ok {
			list, err := s.deps.Extracts.List(ctx, nil)
			if err != nil {
				return in, err
			}
			modes := map[string]bool{}
			for _, e := range list {
				in.Extracts = append(in.Extracts, s.lineageExtract(ctx, e, modes, false))
			}
		}
	}
	if s.deps.Schedule != nil {
		manage, err := s.has(ctx, authz.SchedulesManage)
		if err != nil {
			return in, err
		}
		admin, err := s.has(ctx, authz.SchedulesAdmin)
		if err != nil {
			return in, err
		}
		if manage || admin {
			// Your own schedules, or everyone's for schedule admins.
			alerts, err := s.deps.Schedule.ListAlerts(ctx, admin)
			if err != nil {
				return in, scheduleError(err)
			}
			for _, a := range alerts {
				in.Alerts = append(in.Alerts, lineage.Scheduled{ID: a.ID.String(), Owner: a.OwnerID.String(), Name: a.Name, TargetKind: a.TargetKind, TargetID: a.TargetID.String()})
			}
			subs, err := s.deps.Schedule.List(ctx, admin)
			if err != nil {
				return in, scheduleError(err)
			}
			for _, x := range subs {
				in.Subscriptions = append(in.Subscriptions, lineage.Scheduled{ID: x.ID.String(), Owner: x.OwnerID.String(), Name: x.Name, TargetKind: x.TargetKind, TargetID: x.TargetID.String()})
			}
		}
	}
	return in, nil
}

const defaultLineageDepth = 2

// checkNodeID rejects IDs that are not of the form kind:key.
func checkNodeID(id string) error {
	kind, key, ok := strings.Cut(id, ":")
	if !ok || key == "" || !lineage.Kind(kind).Valid() {
		return clientError(http.StatusBadRequest, "Not a lineage node ID.")
	}
	return nil
}

// ownerID returns s when it is a user ID, else "".
func ownerID(s string) string {
	if _, err := uuid.Parse(s); err != nil {
		return ""
	}
	return s
}

// toAPILineageNode converts a node. names maps owner IDs to display names; a
// node's owner is shown only when its name is known.
func toAPILineageNode(n lineage.Node, names map[uuid.UUID]string) gen.LineageNode {
	out := gen.LineageNode{Id: n.ID, Kind: gen.LineageKind(n.Kind), Name: n.Name}
	if id, err := uuid.Parse(n.Owner); err == nil {
		if name, ok := names[id]; ok && name != "" {
			out.Owner = &name
		}
	}
	if n.Ref != "" {
		out.Ref = &n.Ref
	}
	if n.Detail != "" {
		out.Detail = &n.Detail
	}
	if q := n.Quality; q != nil {
		aq := gen.LineageQuality{ChangedAt: q.ChangedAt, RefreshedAt: q.RefreshedAt}
		if q.Certified {
			aq.Certified = &q.Certified
		}
		if q.Deprecated {
			aq.Deprecated = &q.Deprecated
		}
		if q.Stale {
			aq.Stale = &q.Stale
		}
		if q.StaleReason != "" {
			r := gen.LineageQualityStaleReason(q.StaleReason)
			aq.StaleReason = &r
		}
		if q.Contact != "" {
			aq.Contact = &q.Contact
		}
		if len(q.DeprecatedUpstream) > 0 {
			aq.DeprecatedUpstream = &q.DeprecatedUpstream
		}
		if len(q.StaleUpstream) > 0 {
			aq.StaleUpstream = &q.StaleUpstream
		}
		out.Quality = &aq
	}
	return out
}

// GetLineage implements gen.StrictServerInterface.
func (s *Server) GetLineage(ctx context.Context, req gen.GetLineageRequestObject) (gen.GetLineageResponseObject, error) {
	if req.Params.Focus != nil {
		if err := checkNodeID(*req.Params.Focus); err != nil {
			return nil, err
		}
	}
	in, err := s.lineageInputs(ctx)
	if err != nil {
		return nil, err
	}
	g := lineage.Build(in)
	var v lineage.View
	out := gen.LineageGraph{}
	if req.Params.Focus == nil {
		v = g.Overview()
	} else {
		up, down := defaultLineageDepth, defaultLineageDepth
		if req.Params.Up != nil {
			up = *req.Params.Up
		}
		if req.Params.Down != nil {
			down = *req.Params.Down
		}
		var ok bool
		// An object that is not visible is as good as absent: 404, never 403.
		if v, ok = g.Around(*req.Params.Focus, up, down); !ok {
			return nil, errNotFound
		}
		out.Focus = req.Params.Focus
	}
	out.Truncated = v.Truncated
	out.Nodes = make([]gen.LineageNode, len(v.Nodes))
	for i, n := range v.Nodes {
		out.Nodes[i] = toAPILineageNode(n, nil)
	}
	out.Edges = make([]gen.LineageEdge, len(v.Edges))
	for i, e := range v.Edges {
		out.Edges[i] = gen.LineageEdge{
			From: e.From, To: e.To, Relation: gen.LineageEdgeRelation(e.Relation),
			Confidence: gen.LineageEdgeConfidence(e.Confidence), Score: e.Score,
		}
	}
	return gen.GetLineage200JSONResponse(out), nil
}

// GetLineageImpact implements gen.StrictServerInterface.
func (s *Server) GetLineageImpact(ctx context.Context, req gen.GetLineageImpactRequestObject) (gen.GetLineageImpactResponseObject, error) {
	if err := checkNodeID(req.Params.Node); err != nil {
		return nil, err
	}
	in, err := s.lineageInputs(ctx)
	if err != nil {
		return nil, err
	}
	imp, ok := lineage.Build(in).ImpactOf(req.Params.Node)
	if !ok {
		return nil, errNotFound
	}
	out := gen.LineageImpact{
		Root:     toAPILineageNode(imp.Root, nil),
		Affected: make([]gen.LineageAffected, len(imp.Affected)),
		Counts:   make(map[string]int, len(imp.Counts)),
	}
	names := s.ownerNames(ctx, imp.Affected)
	for i, a := range imp.Affected {
		out.Affected[i] = gen.LineageAffected{
			Node: toAPILineageNode(a.Node, names), Distance: a.Distance,
			Confidence: gen.LineageAffectedConfidence(a.Confidence), Score: a.Score,
		}
	}
	for k, n := range imp.Counts {
		out.Counts[string(k)] = n
	}
	return gen.GetLineageImpact200JSONResponse(out), nil
}

// ownerNames resolves the owners of the affected objects to display names.
func (s *Server) ownerNames(ctx context.Context, affected []lineage.Affected) map[uuid.UUID]string {
	if s.deps.Schedule == nil {
		return nil
	}
	seen := map[uuid.UUID]bool{}
	var ids []uuid.UUID
	for _, a := range affected {
		if id, err := uuid.Parse(a.Node.Owner); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return s.deps.Schedule.UserNames(ctx, ids)
}

// lineageInputsAll loads every object without checking access. It is only for
// telling owners about a change that affects them: what it produces is turned
// into messages to each owner about their own objects, never shown as it is.
func (s *Server) lineageInputsAll(ctx context.Context) (lineage.Inputs, error) {
	var in lineage.Inputs
	if s.deps.Semantic == nil || s.deps.Content == nil {
		return in, errNoLineage
	}
	ms, err := s.deps.Semantic.List(ctx)
	if err != nil {
		return in, err
	}
	for _, m := range ms {
		in.Models = append(in.Models, lineage.Model{ID: m.ID.String(), Model: m.Model, UpdatedAt: m.UpdatedAt})
	}
	items, err := s.deps.Content.ListAllDefinitions(ctx, content.KindQuestion, content.KindDashboard)
	if err != nil {
		return in, err
	}
	for _, it := range items {
		c := lineage.Content{ID: it.ID.String(), Name: it.Name, Definition: it.Definition, Owner: ownerID(it.CreatedBy), UpdatedAt: it.UpdatedAt}
		if it.Kind == content.KindDashboard {
			in.Dashboards = append(in.Dashboards, c)
		} else {
			in.Questions = append(in.Questions, c)
		}
	}
	if s.deps.DataSources != nil {
		list, err := s.deps.DataSources.List(ctx)
		if err != nil {
			return in, err
		}
		for _, d := range list {
			in.DataSources = append(in.DataSources, s.lineageDataSource(ctx, d.ID, d.Name))
		}
	}
	if s.deps.Extracts != nil {
		list, err := s.deps.Extracts.ListAll(ctx)
		if err != nil {
			return in, err
		}
		modes := map[string]bool{}
		for _, e := range list {
			in.Extracts = append(in.Extracts, s.lineageExtract(ctx, e, modes, true))
		}
	}
	if s.deps.Schedule != nil {
		alerts, subs, err := s.deps.Schedule.ListAllOwned(ctx)
		if err != nil {
			return in, err
		}
		for _, a := range alerts {
			in.Alerts = append(in.Alerts, lineage.Scheduled{ID: a.ID.String(), Owner: a.OwnerID.String(), Name: a.Name, TargetKind: a.TargetKind, TargetID: a.TargetID.String()})
		}
		for _, x := range subs {
			in.Subscriptions = append(in.Subscriptions, lineage.Scheduled{ID: x.ID.String(), Owner: x.OwnerID.String(), Name: x.Name, TargetKind: x.TargetKind, TargetID: x.TargetID.String()})
		}
	}
	return in, nil
}

// PreviewLineageChange implements gen.StrictServerInterface.
func (s *Server) PreviewLineageChange(ctx context.Context, req gen.PreviewLineageChangeRequestObject) (gen.PreviewLineageChangeResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	stored, err := st.Get(ctx, req.Body.ModelId)
	if err != nil {
		return nil, err
	}
	next, err := modelFromAPI(&req.Body.Model)
	if err != nil {
		return nil, err
	}
	changes := lineage.DiffModel(req.Body.ModelId.String(), stored.Model, next)
	in, err := s.lineageInputs(ctx)
	if err != nil {
		return nil, err
	}
	p := lineage.Build(in).PreviewChanges(changes)
	names := s.ownerNames(ctx, p.Affected)
	out := gen.LineagePreview{
		Changes:   make([]gen.LineageChange, len(p.Changes)),
		Affected:  make([]gen.LineageAffected, len(p.Affected)),
		Counts:    map[string]int{},
		Certified: stored.Model.Certified,
		Blocked:   s.blocksChange(stored.Model, next, changes),
	}
	for i, c := range p.Changes {
		out.Changes[i] = gen.LineageChange{Node: c.Node, Kind: gen.LineageKind(c.Kind), Name: c.Name, Change: gen.LineageChangeChange(c.Change)}
	}
	for i, a := range p.Affected {
		out.Affected[i] = gen.LineageAffected{
			Node: toAPILineageNode(a.Node, names), Distance: a.Distance,
			Confidence: gen.LineageAffectedConfidence(a.Confidence), Score: a.Score,
		}
		out.Counts[string(a.Node.Kind)]++
	}
	return gen.PreviewLineageChange200JSONResponse(out), nil
}

// blocksChange reports whether the instance refuses this save: breaking
// changes to a certified model, unless the same save removes the
// certification.
func (s *Server) blocksChange(old, next *semantic.Model, changes []lineage.FieldChange) bool {
	return s.deps.LineageBlockCertified && old.Certified && next.Certified && len(changes) > 0
}

// notifyOwners tells the owners of content affected by a saved breaking
// change, best effort: a failure is logged and never fails the save. Each
// owner learns only about their own objects.
func (s *Server) notifyOwners(ctx context.Context, modelID uuid.UUID, modelName string, changes []lineage.FieldChange, actor *uuid.UUID) {
	if s.deps.Schedule == nil || len(changes) == 0 {
		return
	}
	in, err := s.lineageInputsAll(ctx)
	if err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "lineage: load for owner notice", "error", logging.ErrorText(err))
		return
	}
	p := lineage.Build(in).PreviewChanges(changes)
	byOwner := map[uuid.UUID][]lineage.Node{}
	for _, a := range p.Affected {
		id, err := uuid.Parse(a.Node.Owner)
		if err != nil || (actor != nil && id == *actor) {
			continue
		}
		switch a.Node.Kind {
		case lineage.KindQuestion, lineage.KindDashboard, lineage.KindAlert, lineage.KindSubscription:
			byOwner[id] = append(byOwner[id], a.Node)
		}
	}
	if len(byOwner) == 0 {
		return
	}
	owners := make([]uuid.UUID, 0, len(byOwner))
	for id := range byOwner {
		owners = append(owners, id)
	}
	fields := make([]string, len(changes))
	for i, c := range changes {
		fields[i] = c.Name + " (" + strings.ReplaceAll(c.Change, "_", " ") + ")"
	}
	s.deps.Schedule.NotifyUsers(ctx, owners, schedule.Notice{
		Event: "model.changed", Subject: "A change to the model " + modelName + " may affect your content",
		Link: "/lineage?focus=model:" + modelID.String(), TargetType: "semantic_model", TargetID: modelID.String(),
		Text: func(user uuid.UUID) string {
			var b strings.Builder
			b.WriteString("The model " + modelName + " was changed in a way that can affect content you own.\n\nChanged: " + strings.Join(fields, ", ") + "\n\nYour content that depends on it:\n")
			for _, n := range byOwner[user] {
				b.WriteString("- " + string(n.Kind) + ": " + n.Name + "\n")
			}
			return b.String()
		},
	})
}

// schemaSyncStale is how old the last successful schema sync may be (the
// catalogue syncs daily) before the data source is flagged.
const schemaSyncStale = 72 * time.Hour

// lineageDataSource adds the freshness of the schema catalogue.
func (s *Server) lineageDataSource(ctx context.Context, id uuid.UUID, name string) lineage.DataSource {
	d := lineage.DataSource{ID: id.String(), Name: name}
	if s.deps.Catalog == nil {
		return d
	}
	st, err := s.deps.Catalog.SyncState(ctx, id)
	if err != nil {
		return d
	}
	var last *time.Time
	if st != nil && st.FinishedAt != nil && st.Status != "failed" {
		last = st.FinishedAt
	}
	d.SchemaSyncedAt = last
	d.SchemaStale = last == nil || time.Since(*last) > schemaSyncStale
	return d
}

// lineageExtract converts an extract with its freshness: failing, never
// loaded, or older than its maximum staleness. It also works out whether
// queries are answered from it (its model or data source is in extract or
// auto mode); modes caches the answers per scope.
func (s *Server) lineageExtract(ctx context.Context, e extract.Extract, modes map[string]bool, unchecked bool) lineage.Extract {
	x := lineage.Extract{
		ID: e.ID.String(), Name: e.Input.Name, DataSourceID: e.DataSourceID.String(),
		SourceKind: e.Input.SourceKind, SourceSchema: e.Input.SourceSchema, SourceTable: e.Input.SourceTable,
		Columns: e.Input.Columns,
	}
	if e.Input.ModelID != nil {
		x.ModelID = e.Input.ModelID.String()
	}
	if e.Serving != nil {
		t := e.Serving.RefreshedAt
		x.RefreshedAt = &t
	}
	switch {
	case e.Status == extract.StatusFailed || e.ConsecutiveFailures > 0:
		x.Stale = lineage.StaleFailing
	case e.Serving == nil:
		x.Stale = lineage.StaleNever
	case e.Input.MaxStaleness > 0 && time.Since(e.Serving.RefreshedAt) > e.Input.MaxStaleness:
		x.Stale = lineage.StaleOverdue
	}
	if x.Stale != "" && s.deps.Extracts != nil {
		serves := func(kind string, id uuid.UUID) bool {
			key := kind + ":" + id.String()
			if v, ok := modes[key]; ok {
				return v
			}
			var mode string
			var err error
			if unchecked {
				mode, err = s.deps.Extracts.ModeOf(ctx, kind, id)
			} else {
				var m extract.Mode
				m, err = s.deps.Extracts.GetMode(ctx, kind, id)
				mode = m.Mode
			}
			modes[key] = err == nil && mode != extract.ModeLive
			return modes[key]
		}
		x.Serving = serves(extract.ScopeDataSource, e.DataSourceID) ||
			(e.Input.ModelID != nil && serves(extract.ScopeModel, *e.Input.ModelID))
	}
	return x
}

// contentSignals returns, for questions and dashboards, how many deprecated
// or stale objects each is built on, as counts only. It uses the instance-wide
// graph so that a viewer who cannot see a deprecated model still learns that
// their question depends on one; nothing about the model is returned.
func (s *Server) contentSignals(ctx context.Context) (map[string]lineage.Flags, error) {
	in, err := s.lineageInputsAll(ctx)
	if err != nil {
		return nil, err
	}
	g := lineage.Build(in)
	out := map[string]lineage.Flags{}
	for _, q := range in.Questions {
		if f, ok := g.FlagsOf(lineage.NodeID(lineage.KindQuestion, q.ID)); ok {
			out[q.ID] = f
		}
	}
	for _, d := range in.Dashboards {
		if f, ok := g.FlagsOf(lineage.NodeID(lineage.KindDashboard, d.ID)); ok {
			out[d.ID] = f
		}
	}
	return out, nil
}
