package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/lineage"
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
					in.DataSources = append(in.DataSources, lineage.DataSource{ID: d.ID.String(), Name: d.Name})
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
				in.Models = append(in.Models, lineage.Model{ID: m.ID.String(), Model: m.Model})
			}
		}
	}
	items, err := s.deps.Content.ListViewableDefinitions(ctx, content.KindQuestion, content.KindDashboard)
	if err != nil {
		return in, err
	}
	for _, it := range items {
		c := lineage.Content{ID: it.ID.String(), Name: it.Name, Definition: it.Definition}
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
			for _, e := range list {
				x := lineage.Extract{
					ID: e.ID.String(), Name: e.Input.Name, DataSourceID: e.DataSourceID.String(),
					SourceKind: e.Input.SourceKind, SourceSchema: e.Input.SourceSchema, SourceTable: e.Input.SourceTable,
					Columns: e.Input.Columns,
				}
				if e.Input.ModelID != nil {
					x.ModelID = e.Input.ModelID.String()
				}
				in.Extracts = append(in.Extracts, x)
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
				in.Alerts = append(in.Alerts, lineage.Scheduled{ID: a.ID.String(), Name: a.Name, TargetKind: a.TargetKind, TargetID: a.TargetID.String()})
			}
			subs, err := s.deps.Schedule.List(ctx, admin)
			if err != nil {
				return in, scheduleError(err)
			}
			for _, x := range subs {
				in.Subscriptions = append(in.Subscriptions, lineage.Scheduled{ID: x.ID.String(), Name: x.Name, TargetKind: x.TargetKind, TargetID: x.TargetID.String()})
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

func toAPILineageNode(n lineage.Node) gen.LineageNode {
	out := gen.LineageNode{Id: n.ID, Kind: gen.LineageKind(n.Kind), Name: n.Name}
	if n.Ref != "" {
		out.Ref = &n.Ref
	}
	if n.Detail != "" {
		out.Detail = &n.Detail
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
		out.Nodes[i] = toAPILineageNode(n)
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
		Root:     toAPILineageNode(imp.Root),
		Affected: make([]gen.LineageAffected, len(imp.Affected)),
		Counts:   make(map[string]int, len(imp.Counts)),
	}
	for i, a := range imp.Affected {
		out.Affected[i] = gen.LineageAffected{
			Node: toAPILineageNode(a.Node), Distance: a.Distance,
			Confidence: gen.LineageAffectedConfidence(a.Confidence), Score: a.Score,
		}
	}
	for k, n := range imp.Counts {
		out.Counts[string(k)] = n
	}
	return gen.GetLineageImpact200JSONResponse(out), nil
}
