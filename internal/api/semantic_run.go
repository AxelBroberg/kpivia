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
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	if s.deps.DataSources == nil || s.deps.AuthzService == nil {
		return nil, errNoSemantic
	}
	q, err := queryFromAPI(r.Body.Query)
	if err != nil {
		return nil, err
	}
	p, err := st.Project(ctx)
	if err != nil {
		return nil, err
	}
	name, err := queryDataSource(p, q)
	if err != nil {
		return nil, err
	}
	src, err := s.dataSourceByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := s.requireDataSource(ctx, authz.LevelView, src.ID); err != nil {
		return nil, err
	}
	d, err := s.dialectOf(src.Kind)
	if err != nil {
		return nil, err
	}

	// Policies fail closed: without a signed-in user there is no principal.
	user, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, authz.ErrDenied
	}
	pc, err := s.deps.AuthzService.PolicyContext(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	pol, err := st.Policies(ctx)
	if err != nil {
		return nil, err
	}
	c, err := semantic.Compile(p, d, q, semantic.CompileOptions{
		Policies: pol.Set,
		Principal: &semantic.Principal{
			UserID: user.ID.String(), Groups: pc.Groups, Attributes: pc.Attributes, Unrestricted: pc.Unrestricted,
		},
	})
	if err != nil {
		return nil, err
	}

	req := query.Request{DataSourceID: src.ID, SQL: c.SQL, Args: c.Args}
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

// queryDataSource names the data source of the models a query reads. The
// compiler rejects queries that mix data sources.
func queryDataSource(p *semantic.Project, q *semantic.Query) (string, error) {
	var refs []string
	refs = append(refs, q.Measures...)
	for _, d := range q.Dimensions {
		refs = append(refs, d.Field)
	}
	for _, f := range q.Filters {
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
