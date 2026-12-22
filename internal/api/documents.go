// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func toAPIDocument(i content.Item) (gen.Document, error) {
	var def gen.DocumentDefinition
	if err := json.Unmarshal(i.Definition, &def); err != nil {
		return gen.Document{}, fmt.Errorf("stored document definition: %w", err)
	}
	return gen.Document{
		Id: i.ID, Kind: gen.DocumentKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name, Description: i.Description,
		Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		Definition: def,
	}, nil
}

func documentInput(name string, description *string, def gen.DocumentDefinition, comment *string) (content.ItemInput, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return content.ItemInput{}, fmt.Errorf("%w: definition", content.ErrInvalid)
	}
	return content.ItemInput{Name: name, Description: deref(description), Definition: raw, Comment: deref(comment)}, nil
}

// CreateDocument implements gen.StrictServerInterface.
func (s *Server) CreateDocument(ctx context.Context, req gen.CreateDocumentRequestObject) (gen.CreateDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := documentInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	if err := s.requireSQLAuthoring(ctx, in.Definition, nil); err != nil {
		return nil, err
	}
	item, err := svc.CreateItem(ctx, content.KindDocument, req.Body.CollectionId, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.CreateDocument201JSONResponse(q), nil
}

// GetDocument implements gen.StrictServerInterface.
func (s *Server) GetDocument(ctx context.Context, req gen.GetDocumentRequestObject) (gen.GetDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.GetDocument200JSONResponse(q), nil
}

// UpdateDocument implements gen.StrictServerInterface.
func (s *Server) UpdateDocument(ctx context.Context, req gen.UpdateDocumentRequestObject) (gen.UpdateDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := documentInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	prev, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	if err := s.requireSQLAuthoring(ctx, in.Definition, prev.Definition); err != nil {
		return nil, err
	}
	item, err := svc.UpdateItem(ctx, content.KindDocument, req.DocumentId, req.Body.Version, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.UpdateDocument200JSONResponse(q), nil
}

// DeleteDocument implements gen.StrictServerInterface.
func (s *Server) DeleteDocument(ctx context.Context, req gen.DeleteDocumentRequestObject) (gen.DeleteDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteItem(ctx, content.KindDocument, req.DocumentId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteDocument204Response{}, nil
}

// MoveDocument implements gen.StrictServerInterface.
func (s *Server) MoveDocument(ctx context.Context, req gen.MoveDocumentRequestObject) (gen.MoveDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.MoveItem(ctx, content.KindDocument, req.DocumentId, req.Body.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.MoveDocument200JSONResponse(q), nil
}

// ListDocumentVersions implements gen.StrictServerInterface.
func (s *Server) ListDocumentVersions(ctx context.Context, req gen.ListDocumentVersionsRequestObject) (gen.ListDocumentVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListVersions(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListDocumentVersions200JSONResponse{Items: make([]gen.VersionSummary, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, toAPIVersionSummary(v))
	}
	return out, nil
}

// GetDocumentVersion implements gen.StrictServerInterface.
func (s *Server) GetDocumentVersion(ctx context.Context, req gen.GetDocumentVersionRequestObject) (gen.GetDocumentVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	v, err := svc.GetVersion(ctx, content.KindDocument, req.DocumentId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.DocumentDefinition
	if err := json.Unmarshal(v.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored document definition: %w", err)
	}
	sum := toAPIVersionSummary(v.VersionSummary)
	return gen.GetDocumentVersion200JSONResponse{
		Version: sum.Version, Name: sum.Name, Description: sum.Description, Comment: sum.Comment,
		RestoredFrom: sum.RestoredFrom, CreatedBy: sum.CreatedBy, CreatedAt: sum.CreatedAt, Definition: def,
	}, nil
}

// RestoreDocumentVersion implements gen.StrictServerInterface.
func (s *Server) RestoreDocumentVersion(ctx context.Context, req gen.RestoreDocumentVersionRequestObject) (gen.RestoreDocumentVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.RestoreVersion(ctx, content.KindDocument, req.DocumentId, req.Version, req.Body.CurrentVersion)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.RestoreDocumentVersion200JSONResponse(q), nil
}

// DiffDocumentVersions implements gen.StrictServerInterface.
func (s *Server) DiffDocumentVersions(ctx context.Context, req gen.DiffDocumentVersionsRequestObject) (gen.DiffDocumentVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	changes, err := svc.DiffVersions(ctx, content.KindDocument, req.DocumentId, req.Params.From, req.Params.To)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.DiffDocumentVersions200JSONResponse{Items: make([]gen.VersionChange, 0, len(changes))}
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

// ListDocumentAccess implements gen.StrictServerInterface.
func (s *Server) ListDocumentAccess(ctx context.Context, req gen.ListDocumentAccessRequestObject) (gen.ListDocumentAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.ItemAccess(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListDocumentAccess200JSONResponse(s.namedGrants(ctx, grants)), nil
}

// SetDocumentAccess implements gen.StrictServerInterface.
func (s *Server) SetDocumentAccess(ctx context.Context, req gen.SetDocumentAccessRequestObject) (gen.SetDocumentAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetItemAccess(ctx, content.KindDocument, req.DocumentId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetDocumentAccess204Response{}, nil
}

// storedDocQuery is a query of a document definition, as stored.
type storedDocQuery struct {
	ID    string          `json:"id"`
	Query json.RawMessage `json:"query"`
}

// sqlText is the statement and data source of a stored SQL query.
type sqlText struct {
	Kind         string `json:"kind"`
	DataSourceID string `json:"dataSourceId"`
	SQL          string `json:"sql"`
}

func storedDocQueries(definition json.RawMessage) []storedDocQuery {
	var d struct {
		Queries []storedDocQuery `json:"queries"`
	}
	if json.Unmarshal(definition, &d) != nil {
		return nil
	}
	return d.Queries
}

// storedSQL returns the SQL query when q is one.
func storedSQL(q storedDocQuery) (sqlText, bool) {
	var t sqlText
	if json.Unmarshal(q.Query, &t) != nil || t.Kind != "sql" {
		return sqlText{}, false
	}
	return t, true
}

// requireSQLAuthoring checks that the caller may store the SQL queries that
// are new or changed in next compared to prev (nil for a new document).
// Viewers run stored SQL without query.sql, so saving it needs the permission
// it would otherwise take to run it: only people who could run the
// statement themselves can put it in front of others.
func (s *Server) requireSQLAuthoring(ctx context.Context, next, prev json.RawMessage) error {
	// Variables are part of what runs: a changed default or prompt link
	// changes the data a viewer sees, so it takes query.sql as well.
	type key struct {
		sqlText
		variables string
	}
	keyOf := func(q storedDocQuery, t sqlText) key {
		vars, _ := json.Marshal(content.SQLVariables(q.Query))
		return key{t, string(vars)}
	}
	before := map[string]key{}
	for _, q := range storedDocQueries(prev) {
		if t, ok := storedSQL(q); ok {
			before[q.ID] = keyOf(q, t)
		}
	}
	for _, q := range storedDocQueries(next) {
		t, ok := storedSQL(q)
		if !ok || before[q.ID] == keyOf(q, t) {
			continue
		}
		return s.checker().Require(ctx, authz.QuerySQL)
	}
	return nil
}

// findStoredQuery returns the query of the stored definition with the id.
func findStoredQuery(definition json.RawMessage, id string) *storedDocQuery {
	for _, q := range storedDocQueries(definition) {
		if q.ID == id {
			return &q
		}
	}
	return nil
}

// storedQueryRequest turns a query of the saved document into a query
// request for the caller in ctx: prompt answers are checked and bound as
// typed filters, the report's page filters are added (their values are the
// checked answers or the author's), a drill is applied, and the caller needs a
// view grant on the data source. Nothing of the request but the answers and
// the drill steps comes from the client.
func (s *Server) storedQueryRequest(ctx context.Context, item content.Item, stored storedDocQuery, given []promptAnswer, page []pageCondition, drill *drillRequest) (query.Request, error) {
	runs := 0
	return s.storedQueryRequestAt(ctx, item, stored, given, page, drill, filterQueryState{path: []string{stored.ID}, runs: &runs})
}

// storedQueryRequestAt is storedQueryRequest for a query reached through the
// filters of another (st), or the outermost one. Filters on the result of
// another query are resolved here, before the query is compiled, by running
// the inner stored query as the caller.
func (s *Server) storedQueryRequestAt(ctx context.Context, item content.Item, stored storedDocQuery, given []promptAnswer, page []pageCondition, drill *drillRequest, st filterQueryState) (query.Request, error) {
	if _, combined := content.ParseCombination(stored.Query); combined {
		// Combined queries run through their operands (combineStored).
		return query.Request{}, clientError(http.StatusUnprocessableEntity, "A combined query runs through its operands.")
	}
	prompts := content.DocumentPrompts(item.Definition)
	if t, ok := storedSQL(stored); ok {
		if drill != nil {
			return query.Request{}, clientError(http.StatusBadRequest, "A statement cannot be drilled.")
		}
		// The answers are checked; only the variables the statement
		// declares take them, as bound parameters.
		answers, err := checkPromptAnswers(prompts, given)
		if err != nil {
			return query.Request{}, err
		}
		if s.deps.Queries == nil {
			return query.Request{}, errNoQueries
		}
		id, err := uuid.Parse(t.DataSourceID)
		if err != nil || t.SQL == "" {
			return query.Request{}, clientError(http.StatusUnprocessableEntity, "The stored query is incomplete.")
		}
		if err := s.requireDataSource(ctx, authz.LevelView, id); err != nil {
			return query.Request{}, err
		}
		sqlText, args, err := s.bindSQLVariables(ctx, id, t.SQL, content.SQLVariables(stored.Query), prompts, answers)
		if err != nil {
			return query.Request{}, err
		}
		return query.Request{DataSourceID: id, SQL: sqlText, Args: args}, nil
	}
	raw, err := substitutePrompts(stored.Query, prompts, given)
	if err != nil {
		return query.Request{}, err
	}
	if len(content.StoredQueryFilterRefs(raw)) > 0 {
		if s.deps.Queries == nil {
			return query.Request{}, errNoQueries
		}
		fetch := s.innerFilterRunner(ctx, item, given, page, st)
		if raw, err = resolveQueryFilters(raw, item.Definition, st.path, fetch); err != nil {
			return query.Request{}, err
		}
	}
	// Page filters come last, so they narrow whatever the prompts and the drill leave.
	if raw, err = applyPageFilters(raw, page); err != nil {
		return query.Request{}, err
	}
	if drill != nil {
		if raw, err = drillQuery(raw, content.DocumentHierarchies(item.Definition), *drill); err != nil {
			return query.Request{}, err
		}
	}
	var sq gen.SemanticQuery
	if err := json.Unmarshal(raw, &sq); err != nil {
		return query.Request{}, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	return s.semanticRequest(ctx, sq)
}

// documentResult writes a document query's result as a QueryResult.
type documentResult struct{ jsonResult }

func (r documentResult) VisitRunDocumentQueryResponse(w http.ResponseWriter) error {
	return r.VisitRunQueryResponse(w)
}

// RunDocumentQuery implements gen.StrictServerInterface. The query comes
// from the saved definition and never from the request, so the permission to
// read the document is enough to see its data, limited by the caller's own
// data source access and data policies (ADR-0007).
func (s *Server) RunDocumentQuery(ctx context.Context, req gen.RunDocumentQueryRequestObject) (gen.RunDocumentQueryResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	// GetItem needs view access to the document.
	item, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	stored := findStoredQuery(item.Definition, req.QueryId)
	if stored == nil {
		return nil, clientError(http.StatusNotFound, "The document has no such query.")
	}
	var given []promptAnswer
	if b := req.Body; b != nil {
		for _, a := range deref(b.Prompts) {
			given = append(given, promptAnswer{ID: a.Id, Values: a.Values})
		}
	}
	var pageGiven []pageFilterAnswer
	var reportID, sectionID string
	if b := req.Body; b != nil {
		reportID = deref(b.ReportId)
		sectionID = deref(b.SectionId)
		for _, a := range deref(b.PageFilters) {
			pageGiven = append(pageGiven, pageFilterAnswer{ID: a.Id, Values: a.Values})
		}
	}
	page, err := resolvePageFilters(item.Definition, reportID, sectionID, pageGiven)
	if err != nil {
		return nil, err
	}
	var drill *drillRequest
	if b := req.Body; b != nil && b.Drill != nil {
		drill = &drillRequest{HierarchyID: b.Drill.HierarchyId, Values: b.Drill.Values}
	}
	_, combined := content.ParseCombination(stored.Query)
	var r query.Request
	if !combined {
		if r, err = s.storedQueryRequest(ctx, item, *stored, given, page, drill); err != nil {
			return nil, err
		}
	}
	var cache query.CacheMode
	if b := req.Body; b != nil {
		switch deref(b.Cache) {
		case gen.RunDocumentQueryRequestCacheRefresh:
			cache = query.CacheRefresh
		case gen.RunDocumentQueryRequestCacheBypass:
			cache = query.CacheBypass
		case "", gen.RunDocumentQueryRequestCacheUse:
		default:
			return nil, clientError(http.StatusBadRequest, "cache must be use, refresh or bypass.")
		}
		if b.QueryId != nil {
			r.ID = *b.QueryId
		}
	}
	if combined {
		if s.deps.Queries == nil {
			return nil, errNoQueries
		}
		run := s.storedOperandRunner(ctx, item, given, page, drill, cache, 0, r.ID)
		part, err := combineStored(item.Definition, *stored, run, maxCombinedRows, 1)
		if err != nil {
			return nil, err
		}
		if part.id == uuid.Nil {
			part.id, _ = uuid.NewV7()
		}
		return combinedResult{part: part, meta: s.columnMeta(ctx)}, nil
	}
	r.Cache = cache
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
	if err != nil {
		return nil, queryError(err)
	}
	// Semantic results carry the model's labels and number formats, so viewers
	// (who cannot read the models) see "Revenue" and not "orders.revenue".
	var meta map[string]fieldMeta
	if _, isSQL := storedSQL(*stored); !isSQL {
		meta = s.columnMeta(ctx)
	}
	return documentResult{jsonResult{x: x, ctx: ctx, meta: meta}}, nil
}

// documentFieldValues writes the values of a document field as a QueryResult.
type documentFieldValues struct{ jsonResult }

func (r documentFieldValues) VisitListDocumentFieldValuesResponse(w http.ResponseWriter) error {
	return r.VisitRunQueryResponse(w)
}

// maxFieldValues bounds the list a prompt or page filter control is offered.
const maxFieldValues = 1000

// ListDocumentFieldValues implements gen.StrictServerInterface. A viewer
// fills a dropdown of the document without the query builder permission, so
// the field must be one the document itself offers as a list; the values are
// read as the caller, under their data source access and data policies.
func (s *Server) ListDocumentFieldValues(ctx context.Context, req gen.ListDocumentFieldValuesRequestObject) (gen.ListDocumentFieldValuesResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	// GetItem needs view access to the document.
	item, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	field := req.Params.Field
	if !slices.Contains(content.DocumentFilterFields(item.Definition), field) {
		return nil, clientError(http.StatusNotFound, "The document does not offer values for that field.")
	}
	// A cascading prompt's list is narrowed by the parent's answer, built here
	// from the saved document: the request names no field, operator or query.
	var parent []string
	if req.Params.Parent != nil {
		parent = *req.Params.Parent
	}
	var promptID string
	if req.Params.PromptId != nil {
		promptID = *req.Params.PromptId
	}
	narrow, err := cascadeFilter(item.Definition, field, promptID, parent)
	if err != nil {
		return nil, err
	}
	q := &semantic.Query{
		Dimensions: []semantic.QueryDim{{Field: field}},
		Distinct:   true,
		Limit:      maxFieldValues,
		Sort:       []semantic.QuerySort{{Field: field}},
	}
	if narrow != nil {
		q.Filters = []*semantic.QueryFilter{narrow}
	}
	r, err := s.semanticRequestFor(ctx, q)
	if err != nil {
		return nil, err
	}
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
	if err != nil {
		return nil, queryError(err)
	}
	return documentFieldValues{jsonResult{x: x, ctx: ctx}}, nil
}
