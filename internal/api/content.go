// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/lineage"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

var errNoContent = clientError(http.StatusServiceUnavailable, "Content needs the metadata database.")

func (s *Server) content() (*content.Service, error) {
	if s.deps.Content == nil {
		return nil, errNoContent
	}
	return s.deps.Content, nil
}

// contentError maps service errors onto problem responses. Authorisation
// errors pass through to responseError.
func contentError(err error) error {
	switch {
	case errors.Is(err, content.ErrNotFound):
		return errNotFound
	case errors.Is(err, content.ErrConflict):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, content.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	}
	return err
}

func toAPICollection(c content.Collection) gen.Collection {
	return gen.Collection{Id: c.ID, ParentId: c.ParentID, Name: c.Name, Description: c.Description,
		CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func fromAPICollection(in gen.CollectionInput) content.CollectionInput {
	return content.CollectionInput{ParentID: in.ParentId, Name: in.Name, Description: deref(in.Description)}
}

func toAPIItem(i content.ItemSummary) gen.ContentItem {
	return gen.ContentItem{Id: i.ID, Kind: gen.ContentItemKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name,
		Description: i.Description, Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy,
		CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt}
}

func toAPIQuestion(i content.Item) (gen.Question, error) {
	var def gen.QuestionDefinition
	if err := json.Unmarshal(i.Definition, &def); err != nil {
		return gen.Question{}, fmt.Errorf("stored question definition: %w", err)
	}
	return gen.Question{
		Id: i.ID, Kind: gen.QuestionKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name, Description: i.Description,
		Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		Definition: def,
	}, nil
}

func questionInput(name string, description *string, def gen.QuestionDefinition, comment *string) (content.ItemInput, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return content.ItemInput{}, fmt.Errorf("%w: definition", content.ErrInvalid)
	}
	return content.ItemInput{Name: name, Description: deref(description), Definition: raw, Comment: deref(comment)}, nil
}

func toAPIDashboard(i content.Item) (gen.Dashboard, error) {
	var def gen.DashboardDefinition
	if err := json.Unmarshal(i.Definition, &def); err != nil {
		return gen.Dashboard{}, fmt.Errorf("stored dashboard definition: %w", err)
	}
	return gen.Dashboard{
		Id: i.ID, Kind: gen.DashboardKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name, Description: i.Description,
		Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		Definition: def,
	}, nil
}

func dashboardInput(name string, description *string, def gen.DashboardDefinition, comment *string) (content.ItemInput, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return content.ItemInput{}, fmt.Errorf("%w: definition", content.ErrInvalid)
	}
	return content.ItemInput{Name: name, Description: deref(description), Definition: raw, Comment: deref(comment)}, nil
}

func toAPIVersionSummary(v content.VersionSummary) gen.VersionSummary {
	return gen.VersionSummary{Version: v.Version, Name: v.Name, Description: v.Description, Comment: v.Comment,
		RestoredFrom: v.RestoredFrom, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt}
}

func toAPIGrants(grants []authz.ResourceGrant) gen.ResourceGrantList {
	out := gen.ResourceGrantList{Grants: make([]gen.ResourceGrant, 0, len(grants))}
	for _, g := range grants {
		out.Grants = append(out.Grants, gen.ResourceGrant{
			Principal: gen.Principal{Type: gen.PrincipalType(g.Principal.Type), Id: g.Principal.ID},
			Level:     gen.ResourceGrantLevel(g.Level.String()),
		})
	}
	return out
}

// namedGrants is toAPIGrants with the display names, for sharing: a
// grant alone carries ids. A name that cannot be read is left out.
func (s *Server) namedGrants(ctx context.Context, grants []authz.ResourceGrant) gen.ResourceGrantList {
	out := toAPIGrants(grants)
	groups := map[uuid.UUID]string{}
	if svc, err := s.access(); err == nil {
		if list, err := svc.ListGroups(ctx); err == nil {
			for _, g := range list {
				groups[g.ID] = g.Name
			}
		}
	}
	for i, g := range grants {
		name := groups[g.Principal.ID]
		if g.Principal.Type == authz.PrincipalUser && s.deps.Auth != nil {
			if u, err := s.deps.Auth.GetUser(ctx, g.Principal.ID); err == nil {
				name = u.DisplayName
			}
		}
		out.Grants[i].Name = nonEmpty(name)
	}
	return out
}

func fromAPIGrant(g *gen.ResourceGrant) (authz.Principal, authz.Level, error) {
	if g == nil {
		return authz.Principal{}, authz.LevelNone, errMissingBody
	}
	p, err := toPrincipal(g.Principal.Type, g.Principal.Id)
	if err != nil {
		return authz.Principal{}, authz.LevelNone, err
	}
	level := authz.LevelNone
	if g.Level != gen.ResourceGrantLevelNone {
		l, ok := authz.ParseLevel(string(g.Level))
		if !ok {
			return authz.Principal{}, authz.LevelNone, fmt.Errorf("%w: level", authz.ErrInvalid)
		}
		level = l
	}
	return p, level, nil
}

// ListCollections implements gen.StrictServerInterface.
func (s *Server) ListCollections(ctx context.Context, _ gen.ListCollectionsRequestObject) (gen.ListCollectionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListCollections(ctx)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListCollections200JSONResponse{Items: make([]gen.Collection, 0, len(list))}
	for _, c := range list {
		out.Items = append(out.Items, toAPICollection(c))
	}
	return out, nil
}

// CreateCollection implements gen.StrictServerInterface.
func (s *Server) CreateCollection(ctx context.Context, req gen.CreateCollectionRequestObject) (gen.CreateCollectionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	c, err := svc.CreateCollection(ctx, fromAPICollection(*req.Body))
	if err != nil {
		return nil, contentError(err)
	}
	return gen.CreateCollection201JSONResponse(toAPICollection(c)), nil
}

// GetCollection implements gen.StrictServerInterface.
func (s *Server) GetCollection(ctx context.Context, req gen.GetCollectionRequestObject) (gen.GetCollectionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	d, err := svc.GetCollection(ctx, req.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.CollectionDetail{
		Id: d.ID, ParentId: d.ParentID, Name: d.Name, Description: d.Description,
		CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		Ancestors: make([]gen.Collection, 0, len(d.Ancestors)),
	}
	for _, a := range d.Ancestors {
		out.Ancestors = append(out.Ancestors, toAPICollection(a))
	}
	return gen.GetCollection200JSONResponse(out), nil
}

// UpdateCollection implements gen.StrictServerInterface.
func (s *Server) UpdateCollection(ctx context.Context, req gen.UpdateCollectionRequestObject) (gen.UpdateCollectionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	c, err := svc.UpdateCollection(ctx, req.CollectionId, fromAPICollection(*req.Body))
	if err != nil {
		return nil, contentError(err)
	}
	return gen.UpdateCollection200JSONResponse(toAPICollection(c)), nil
}

// DeleteCollection implements gen.StrictServerInterface.
func (s *Server) DeleteCollection(ctx context.Context, req gen.DeleteCollectionRequestObject) (gen.DeleteCollectionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteCollection(ctx, req.CollectionId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteCollection204Response{}, nil
}

// ListCollectionAccess implements gen.StrictServerInterface.
func (s *Server) ListCollectionAccess(ctx context.Context, req gen.ListCollectionAccessRequestObject) (gen.ListCollectionAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.CollectionAccess(ctx, req.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListCollectionAccess200JSONResponse(toAPIGrants(grants)), nil
}

// SetCollectionAccess implements gen.StrictServerInterface.
func (s *Server) SetCollectionAccess(ctx context.Context, req gen.SetCollectionAccessRequestObject) (gen.SetCollectionAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetCollectionAccess(ctx, req.CollectionId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetCollectionAccess204Response{}, nil
}

// ListContent implements gen.StrictServerInterface.
func (s *Server) ListContent(ctx context.Context, req gen.ListContentRequestObject) (gen.ListContentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	kind := ""
	if req.Params.Kind != nil {
		kind = string(*req.Params.Kind)
	}
	list, err := svc.ListItems(ctx, kind, req.Params.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListContent200JSONResponse{Items: make([]gen.ContentItem, 0, len(list))}
	for _, i := range list {
		out.Items = append(out.Items, toAPIItem(i))
	}
	return out, nil
}

// CreateQuestion implements gen.StrictServerInterface.
func (s *Server) CreateQuestion(ctx context.Context, req gen.CreateQuestionRequestObject) (gen.CreateQuestionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := questionInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	if err := s.requireQuestionSQLAuthoring(ctx, in.Definition, nil); err != nil {
		return nil, err
	}
	item, err := svc.CreateItem(ctx, content.KindQuestion, req.Body.CollectionId, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIQuestion(item)
	if err != nil {
		return nil, err
	}
	return gen.CreateQuestion201JSONResponse(q), nil
}

// GetQuestion implements gen.StrictServerInterface.
func (s *Server) GetQuestion(ctx context.Context, req gen.GetQuestionRequestObject) (gen.GetQuestionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindQuestion, req.QuestionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIQuestion(item)
	if err != nil {
		return nil, err
	}
	return gen.GetQuestion200JSONResponse(q), nil
}

// UpdateQuestion implements gen.StrictServerInterface.
func (s *Server) UpdateQuestion(ctx context.Context, req gen.UpdateQuestionRequestObject) (gen.UpdateQuestionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := questionInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	prev, err := svc.GetItem(ctx, content.KindQuestion, req.QuestionId)
	if err != nil {
		return nil, contentError(err)
	}
	if err := s.requireQuestionSQLAuthoring(ctx, in.Definition, prev.Definition); err != nil {
		return nil, err
	}
	item, err := svc.UpdateItem(ctx, content.KindQuestion, req.QuestionId, req.Body.Version, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIQuestion(item)
	if err != nil {
		return nil, err
	}
	return gen.UpdateQuestion200JSONResponse(q), nil
}

// DeleteQuestion implements gen.StrictServerInterface.
func (s *Server) DeleteQuestion(ctx context.Context, req gen.DeleteQuestionRequestObject) (gen.DeleteQuestionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteItem(ctx, content.KindQuestion, req.QuestionId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteQuestion204Response{}, nil
}

// MoveQuestion implements gen.StrictServerInterface.
func (s *Server) MoveQuestion(ctx context.Context, req gen.MoveQuestionRequestObject) (gen.MoveQuestionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.MoveItem(ctx, content.KindQuestion, req.QuestionId, req.Body.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIQuestion(item)
	if err != nil {
		return nil, err
	}
	return gen.MoveQuestion200JSONResponse(q), nil
}

// ListQuestionVersions implements gen.StrictServerInterface.
func (s *Server) ListQuestionVersions(ctx context.Context, req gen.ListQuestionVersionsRequestObject) (gen.ListQuestionVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListVersions(ctx, content.KindQuestion, req.QuestionId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListQuestionVersions200JSONResponse{Items: make([]gen.VersionSummary, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, toAPIVersionSummary(v))
	}
	return out, nil
}

// GetQuestionVersion implements gen.StrictServerInterface.
func (s *Server) GetQuestionVersion(ctx context.Context, req gen.GetQuestionVersionRequestObject) (gen.GetQuestionVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	v, err := svc.GetVersion(ctx, content.KindQuestion, req.QuestionId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.QuestionDefinition
	if err := json.Unmarshal(v.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored question definition: %w", err)
	}
	sum := toAPIVersionSummary(v.VersionSummary)
	return gen.GetQuestionVersion200JSONResponse{
		Version: sum.Version, Name: sum.Name, Description: sum.Description, Comment: sum.Comment,
		RestoredFrom: sum.RestoredFrom, CreatedBy: sum.CreatedBy, CreatedAt: sum.CreatedAt, Definition: def,
	}, nil
}

// RestoreQuestionVersion implements gen.StrictServerInterface.
func (s *Server) RestoreQuestionVersion(ctx context.Context, req gen.RestoreQuestionVersionRequestObject) (gen.RestoreQuestionVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	cur, err := svc.GetItem(ctx, content.KindQuestion, req.QuestionId)
	if err != nil {
		return nil, contentError(err)
	}
	old, err := svc.GetVersion(ctx, content.KindQuestion, req.QuestionId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	if err := s.requireQuestionSQLAuthoring(ctx, old.Definition, cur.Definition); err != nil {
		return nil, err
	}
	item, err := svc.RestoreVersion(ctx, content.KindQuestion, req.QuestionId, req.Version, req.Body.CurrentVersion)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIQuestion(item)
	if err != nil {
		return nil, err
	}
	return gen.RestoreQuestionVersion200JSONResponse(q), nil
}

// DiffQuestionVersions implements gen.StrictServerInterface.
func (s *Server) DiffQuestionVersions(ctx context.Context, req gen.DiffQuestionVersionsRequestObject) (gen.DiffQuestionVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	changes, err := svc.DiffVersions(ctx, content.KindQuestion, req.QuestionId, req.Params.From, req.Params.To)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.DiffQuestionVersions200JSONResponse{Items: make([]gen.VersionChange, 0, len(changes))}
	for _, c := range changes {
		vc := gen.VersionChange{Path: c.Path}
		if c.Before != nil {
			vc.Before = c.Before
		}
		if c.After != nil {
			vc.After = c.After
		}
		out.Items = append(out.Items, vc)
	}
	return out, nil
}

// ListQuestionAccess implements gen.StrictServerInterface.
func (s *Server) ListQuestionAccess(ctx context.Context, req gen.ListQuestionAccessRequestObject) (gen.ListQuestionAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.ItemAccess(ctx, content.KindQuestion, req.QuestionId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListQuestionAccess200JSONResponse(toAPIGrants(grants)), nil
}

// SetQuestionAccess implements gen.StrictServerInterface.
func (s *Server) SetQuestionAccess(ctx context.Context, req gen.SetQuestionAccessRequestObject) (gen.SetQuestionAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetItemAccess(ctx, content.KindQuestion, req.QuestionId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetQuestionAccess204Response{}, nil
}

// SearchContent implements gen.StrictServerInterface.
func (s *Server) SearchContent(ctx context.Context, req gen.SearchContentRequestObject) (gen.SearchContentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p := content.SearchParams{}
	if req.Params.Q != nil {
		p.Query = *req.Params.Q
	}
	if req.Params.Limit != nil {
		p.Limit = *req.Params.Limit
	}
	if req.Params.Types != nil {
		for _, t := range *req.Params.Types {
			p.Types = append(p.Types, string(t))
		}
	}
	hits, err := svc.Search(ctx, p)
	if err != nil {
		return nil, contentError(err)
	}
	var signals map[string]lineage.Flags
	if deref(req.Params.Signals) && len(hits) > 0 {
		// Best effort: a failure leaves the signals out, never the results.
		if signals, err = s.contentSignals(ctx); err != nil {
			logging.FromContext(ctx).WarnContext(ctx, "search signals", "error", logging.ErrorText(err))
		}
	}
	out := gen.SearchContent200JSONResponse{Items: make([]gen.SearchResult, 0, len(hits))}
	for _, h := range hits {
		r := gen.SearchResult{
			Type: gen.SearchResultType(h.Type), Id: h.ID, Name: h.Name, Description: h.Description,
			CollectionId: h.CollectionID, CollectionName: h.CollectionName, UpdatedAt: h.UpdatedAt,
		}
		if f, ok := signals[h.ID.String()]; ok && (f.DeprecatedUpstream > 0 || f.StaleUpstream > 0) {
			r.Signals = &gen.ContentSignals{DeprecatedUpstream: f.DeprecatedUpstream, StaleUpstream: f.StaleUpstream}
		}
		out.Items = append(out.Items, r)
	}
	return out, nil
}

// CreateDashboard implements gen.StrictServerInterface.
func (s *Server) CreateDashboard(ctx context.Context, req gen.CreateDashboardRequestObject) (gen.CreateDashboardResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := dashboardInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.CreateItem(ctx, content.KindDashboard, req.Body.CollectionId, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDashboard(item)
	if err != nil {
		return nil, err
	}
	return gen.CreateDashboard201JSONResponse(q), nil
}

// GetDashboard implements gen.StrictServerInterface.
func (s *Server) GetDashboard(ctx context.Context, req gen.GetDashboardRequestObject) (gen.GetDashboardResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindDashboard, req.DashboardId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDashboard(item)
	if err != nil {
		return nil, err
	}
	return gen.GetDashboard200JSONResponse(q), nil
}

// UpdateDashboard implements gen.StrictServerInterface.
func (s *Server) UpdateDashboard(ctx context.Context, req gen.UpdateDashboardRequestObject) (gen.UpdateDashboardResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := dashboardInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.UpdateItem(ctx, content.KindDashboard, req.DashboardId, req.Body.Version, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDashboard(item)
	if err != nil {
		return nil, err
	}
	return gen.UpdateDashboard200JSONResponse(q), nil
}

// DeleteDashboard implements gen.StrictServerInterface.
func (s *Server) DeleteDashboard(ctx context.Context, req gen.DeleteDashboardRequestObject) (gen.DeleteDashboardResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteItem(ctx, content.KindDashboard, req.DashboardId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteDashboard204Response{}, nil
}

// MoveDashboard implements gen.StrictServerInterface.
func (s *Server) MoveDashboard(ctx context.Context, req gen.MoveDashboardRequestObject) (gen.MoveDashboardResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.MoveItem(ctx, content.KindDashboard, req.DashboardId, req.Body.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDashboard(item)
	if err != nil {
		return nil, err
	}
	return gen.MoveDashboard200JSONResponse(q), nil
}

// ListDashboardVersions implements gen.StrictServerInterface.
func (s *Server) ListDashboardVersions(ctx context.Context, req gen.ListDashboardVersionsRequestObject) (gen.ListDashboardVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListVersions(ctx, content.KindDashboard, req.DashboardId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListDashboardVersions200JSONResponse{Items: make([]gen.VersionSummary, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, toAPIVersionSummary(v))
	}
	return out, nil
}

// GetDashboardVersion implements gen.StrictServerInterface.
func (s *Server) GetDashboardVersion(ctx context.Context, req gen.GetDashboardVersionRequestObject) (gen.GetDashboardVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	v, err := svc.GetVersion(ctx, content.KindDashboard, req.DashboardId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.DashboardDefinition
	if err := json.Unmarshal(v.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored dashboard definition: %w", err)
	}
	sum := toAPIVersionSummary(v.VersionSummary)
	return gen.GetDashboardVersion200JSONResponse{
		Version: sum.Version, Name: sum.Name, Description: sum.Description, Comment: sum.Comment,
		RestoredFrom: sum.RestoredFrom, CreatedBy: sum.CreatedBy, CreatedAt: sum.CreatedAt, Definition: def,
	}, nil
}

// RestoreDashboardVersion implements gen.StrictServerInterface.
func (s *Server) RestoreDashboardVersion(ctx context.Context, req gen.RestoreDashboardVersionRequestObject) (gen.RestoreDashboardVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.RestoreVersion(ctx, content.KindDashboard, req.DashboardId, req.Version, req.Body.CurrentVersion)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDashboard(item)
	if err != nil {
		return nil, err
	}
	return gen.RestoreDashboardVersion200JSONResponse(q), nil
}

// DiffDashboardVersions implements gen.StrictServerInterface.
func (s *Server) DiffDashboardVersions(ctx context.Context, req gen.DiffDashboardVersionsRequestObject) (gen.DiffDashboardVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	changes, err := svc.DiffVersions(ctx, content.KindDashboard, req.DashboardId, req.Params.From, req.Params.To)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.DiffDashboardVersions200JSONResponse{Items: make([]gen.VersionChange, 0, len(changes))}
	for _, c := range changes {
		vc := gen.VersionChange{Path: c.Path}
		if c.Before != nil {
			vc.Before = c.Before
		}
		if c.After != nil {
			vc.After = c.After
		}
		out.Items = append(out.Items, vc)
	}
	return out, nil
}

// ListDashboardAccess implements gen.StrictServerInterface.
func (s *Server) ListDashboardAccess(ctx context.Context, req gen.ListDashboardAccessRequestObject) (gen.ListDashboardAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.ItemAccess(ctx, content.KindDashboard, req.DashboardId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListDashboardAccess200JSONResponse(s.namedGrants(ctx, grants)), nil
}

// SetDashboardAccess implements gen.StrictServerInterface.
func (s *Server) SetDashboardAccess(ctx context.Context, req gen.SetDashboardAccessRequestObject) (gen.SetDashboardAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetItemAccess(ctx, content.KindDashboard, req.DashboardId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetDashboardAccess204Response{}, nil
}
