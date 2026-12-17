// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/extract/route"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
)

// semanticResult writes a semantic query's result as a QueryResult.
type semanticResult struct{ jsonResult }

func (r semanticResult) VisitRunSemanticQueryResponse(w http.ResponseWriter) error {
	return r.VisitRunQueryResponse(w)
}

// RunSemanticQuery compiles a semantic query for the dialect of its data
// source with the caller's data policies, and runs it.
func (s *Server) RunSemanticQuery(ctx context.Context, r gen.RunSemanticQueryRequestObject) (gen.RunSemanticQueryResponseObject, error) {
	req, err := s.semanticRequest(ctx, r.Body.Query)
	if err != nil {
		return nil, err
	}
	switch deref(r.Body.Cache) {
	case gen.RunSemanticQueryRequestCacheRefresh:
		req.Cache = query.CacheRefresh
	case gen.RunSemanticQueryRequestCacheBypass:
		req.Cache = query.CacheBypass
	case "", gen.RunSemanticQueryRequestCacheUse:
	default:
		return nil, clientError(http.StatusBadRequest, "cache must be use, refresh or bypass.")
	}
	if r.Body.QueryId != nil {
		req.ID = *r.Body.QueryId
	}
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), req)
	if err != nil {
		return nil, queryError(err)
	}
	return semanticResult{jsonResult{x: x, ctx: ctx}}, nil
}

// semanticRequest compiles a semantic query for the dialect of its data
// source with the data policies of the user in ctx, after checking that the
// user may view the data source.
func (s *Server) semanticRequest(ctx context.Context, in gen.SemanticQuery) (query.Request, error) {
	q, err := queryFromAPI(in)
	if err != nil {
		return query.Request{}, err
	}
	return s.semanticRequestFor(ctx, q)
}

// semanticRequestFor is semanticRequest for a query that is already in the
// semantic layer's own form.
func (s *Server) semanticRequestFor(ctx context.Context, q *semantic.Query) (query.Request, error) {
	st, err := s.semanticStore()
	if err != nil {
		return query.Request{}, err
	}
	if s.deps.Queries == nil {
		return query.Request{}, errNoQueries
	}
	if s.deps.DataSources == nil || s.deps.AuthzService == nil {
		return query.Request{}, errNoSemantic
	}
	p, err := st.Project(ctx)
	if err != nil {
		return query.Request{}, err
	}
	name, err := queryDataSource(p, q)
	if err != nil {
		return query.Request{}, err
	}
	src, err := s.dataSourceByName(ctx, name)
	if err != nil {
		return query.Request{}, err
	}
	if err := s.requireDataSource(ctx, authz.LevelView, src.ID); err != nil {
		return query.Request{}, err
	}
	d, err := s.dialectOf(src.Kind)
	if err != nil {
		return query.Request{}, err
	}

	// Policies fail closed: without a signed-in user there is no principal.
	user, ok := auth.CurrentUser(ctx)
	if !ok {
		return query.Request{}, authz.ErrDenied
	}
	pc, err := s.deps.AuthzService.PolicyContext(ctx, user.ID)
	if err != nil {
		return query.Request{}, err
	}
	pol, err := st.Policies(ctx)
	if err != nil {
		return query.Request{}, err
	}
	opts := semantic.CompileOptions{
		Policies: pol.Set,
		Principal: &semantic.Principal{
			UserID: user.ID.String(), Groups: pc.Groups, Attributes: pc.Attributes, Unrestricted: pc.Unrestricted,
		},
	}
	// An extract answers when the data source or model opted in and the
	// extract covers the query; the same policies are compiled in.
	if dec := s.deps.ExtractRouter.Plan(ctx, route.Input{
		Project: p, Query: q, DataSourceID: src.ID, DataSourceName: src.Name, Options: opts,
	}); dec != nil {
		return query.Request{DataSourceID: src.ID, SQL: dec.Compiled.SQL, Args: dec.Compiled.Args, Route: dec.Route}, nil
	}
	c, err := semantic.Compile(p, d, q, opts)
	if err != nil {
		return query.Request{}, err
	}

	return query.Request{DataSourceID: src.ID, SQL: c.SQL, Args: c.Args}, nil
}

// queryDataSource names the data source of the models a query reads. The
// compiler rejects queries that mix data sources.
func queryDataSource(p *semantic.Project, q *semantic.Query) (string, error) {
	var refs []string
	refs = append(refs, q.Measures...)
	for _, d := range q.Dimensions {
		refs = append(refs, d.Field)
	}
	for _, f := range q.AllFilters() {
		refs = append(refs, f.Field)
	}
	refs = append(refs, q.Segments...)
	for _, ref := range refs {
		mod, _, _ := strings.Cut(ref, ".")
		if m := p.Model(mod); m != nil {
			return m.DataSource, nil
		}
	}
	return "", fmt.Errorf("%w: select at least one measure or dimension of a known model", semantic.ErrInvalidQuery)
}

// dataSourceByName finds the data source a model names.
func (s *Server) dataSourceByName(ctx context.Context, name string) (sources.Source, error) {
	all, err := s.deps.DataSources.List(ctx)
	if err != nil {
		return sources.Source{}, dataSourceError(err)
	}
	for _, src := range all {
		if src.Name == name {
			return src, nil
		}
	}
	return sources.Source{}, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The data source %q of the model does not exist.", name))
}

// dialectOf returns the semantic dialect of a connector kind.
func (s *Server) dialectOf(kind datasource.Kind) (semantic.Dialect, error) {
	for _, info := range s.deps.DataSources.Kinds() {
		if info.Kind != kind {
			continue
		}
		if d, ok := dialect.ByName(info.Dialect); ok {
			return d, nil
		}
	}
	return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("Semantic queries do not support %q data sources.", kind))
}
