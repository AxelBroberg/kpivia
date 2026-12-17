// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// GetDashboardOffline implements gen.StrictServerInterface.
func (s *Server) GetDashboardOffline(ctx context.Context, req gen.GetDashboardOfflineRequestObject) (gen.GetDashboardOfflineResponseObject, error) {
	out, err := s.dashboardOffline(ctx, req.DashboardId)
	if err != nil {
		return nil, err
	}
	return gen.GetDashboardOffline200JSONResponse(out), nil
}

// SetDashboardOffline implements gen.StrictServerInterface. The operation
// needs settings.manage; the change is audited by the content service.
func (s *Server) SetDashboardOffline(ctx context.Context, req gen.SetDashboardOfflineRequestObject) (gen.SetDashboardOfflineResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.SetOfflineSettings(ctx, req.DashboardId, content.OfflineSettings{
		Enabled: req.Body.Enabled, AllowRestricted: req.Body.AllowRestricted,
	}); err != nil {
		return nil, contentError(err)
	}
	out, err := s.dashboardOffline(ctx, req.DashboardId)
	if err != nil {
		return nil, err
	}
	return gen.SetDashboardOffline200JSONResponse(out), nil
}

func (s *Server) dashboardOffline(ctx context.Context, id uuid.UUID) (gen.DashboardOffline, error) {
	svc, err := s.content()
	if err != nil {
		return gen.DashboardOffline{}, err
	}
	set, err := svc.OfflineSettings(ctx, id)
	if err != nil {
		return gen.DashboardOffline{}, contentError(err)
	}
	restricted := s.dashboardRestricted(ctx, svc, id)
	return gen.DashboardOffline{
		Enabled:          set.Enabled,
		AllowRestricted:  set.AllowRestricted,
		Restricted:       restricted,
		Allowed:          offlineAllowed(s.deps.OfflineSnapshots, set, restricted),
		RetentionSeconds: int(s.deps.OfflineRetention.Seconds()),
	}, nil
}

// offlineAllowed is the whole rule of ADR-0030: the instance switch, the
// administrator's opt-in, and for restricted data the explicit extra opt-in.
func offlineAllowed(instance bool, set content.OfflineSettings, restricted bool) bool {
	return instance && set.Enabled && (!restricted || set.AllowRestricted)
}

// dashboardRestricted reports whether a row or column policy (ADR-0007)
// restricts the caller on any data source a card of the dashboard reads. It
// fails closed: when it cannot tell, the dashboard counts as restricted.
func (s *Server) dashboardRestricted(ctx context.Context, svc *content.Service, id uuid.UUID) bool {
	item, err := svc.GetItem(ctx, content.KindDashboard, id)
	if err != nil {
		return true
	}
	var dash storedDashboard
	if json.Unmarshal(item.Definition, &dash) != nil {
		return true
	}
	var semanticSources, sqlSources []string
	var proj *semantic.Project
	for _, c := range dash.Cards {
		if c.Type != content.CardQuestion {
			continue
		}
		qid, err := uuid.Parse(c.QuestionID)
		if err != nil {
			continue
		}
		qi, err := svc.GetItem(ctx, content.KindQuestion, qid)
		if err != nil {
			// The viewer cannot open the question, so the card shows no data.
			if errors.Is(err, content.ErrNotFound) || errors.Is(err, authz.ErrDenied) {
				continue
			}
			return true
		}
		var def gen.QuestionDefinition
		if json.Unmarshal(qi.Definition, &def) != nil {
			return true
		}
		switch def.Kind {
		case gen.QuestionDefinitionKind(content.QuestionSQL):
			if def.DataSourceId == nil || s.deps.DataSources == nil {
				return true
			}
			all, err := s.deps.DataSources.List(ctx)
			if err != nil {
				return true
			}
			found := false
			for _, src := range all {
				if src.ID == *def.DataSourceId {
					sqlSources = append(sqlSources, src.Name)
					found = true
				}
			}
			if !found {
				return true
			}
		case gen.QuestionDefinitionKind(content.QuestionSemantic):
			st, err := s.semanticStore()
			if err != nil {
				return true
			}
			if proj == nil {
				if proj, err = st.Project(ctx); err != nil {
					return true
				}
			}
			if def.Query == nil {
				return true
			}
			raw, err := json.Marshal(*def.Query)
			var sq gen.SemanticQuery
			if err != nil || json.Unmarshal(raw, &sq) != nil {
				return true
			}
			q, err := queryFromAPI(sq)
			if err != nil {
				return true
			}
			name, err := queryDataSource(proj, q)
			if err != nil {
				return true
			}
			semanticSources = append(semanticSources, name)
		}
	}
	if len(semanticSources)+len(sqlSources) == 0 {
		return false
	}
	// Policies are defined on the semantic layer; without one nothing restricts.
	st, err := s.semanticStore()
	if err != nil {
		return false
	}
	if proj == nil {
		if proj, err = st.Project(ctx); err != nil {
			return true
		}
	}
	user, ok := auth.CurrentUser(ctx)
	if !ok || s.deps.AuthzService == nil {
		return true
	}
	pc, err := s.deps.AuthzService.PolicyContext(ctx, user.ID)
	if err != nil {
		return true
	}
	pol, err := st.Policies(ctx)
	if err != nil {
		return true
	}
	who := &semantic.Principal{UserID: user.ID.String(), Groups: pc.Groups, Attributes: pc.Attributes, Unrestricted: pc.Unrestricted}
	for _, ds := range append(semanticSources, sqlSources...) {
		if semantic.Restricts(proj, pol.Set, who, ds) {
			return true
		}
	}
	return false
}
