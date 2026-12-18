// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/ai"
	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/query"
)

var errAIDisabled = clientError(http.StatusNotFound, "The AI assistant is not enabled.")

// GetAiStatus implements gen.StrictServerInterface.
func (s *Server) GetAiStatus(_ context.Context, _ gen.GetAiStatusRequestObject) (gen.GetAiStatusResponseObject, error) {
	if s.deps.AI == nil {
		return gen.GetAiStatus200JSONResponse{Enabled: false}, nil
	}
	name := s.deps.AI.Provider.Name()
	share := s.deps.AI.ShareData
	return gen.GetAiStatus200JSONResponse{Enabled: true, Provider: &name, DataSharing: &share}, nil
}

// AskAiQuestion implements gen.StrictServerInterface.
func (s *Server) AskAiQuestion(ctx context.Context, r gen.AskAiQuestionRequestObject) (gen.AskAiQuestionResponseObject, error) {
	if s.deps.AI == nil {
		return nil, errAIDisabled
	}
	user, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, authz.ErrUnauthenticated
	}
	if !s.aiLimit.allow(user.ID.String(), time.Now()) {
		return nil, clientError(http.StatusTooManyRequests, "Too many questions. Wait a moment and try again.")
	}
	cat, err := s.aiCatalog(ctx)
	if err != nil {
		return nil, err
	}

	actor := audit.Actor{Type: audit.ActorUser, ID: user.ID.String(), Name: user.Email}
	ans, err := s.deps.AI.Ask(ctx, actor, r.Body.Question, cat)
	if err != nil {
		return nil, aiError(err)
	}
	sq, err := toAPI[gen.SemanticQuery](ans.Query)
	if err != nil {
		return nil, err
	}
	return gen.AskAiQuestion200JSONResponse{Query: sq, Explanation: ans.Explanation, Provider: ans.Provider}, nil
}

// aiError maps assistant errors onto problem responses. Provider failures
// are reported without detail beyond a status class: the provider's reply
// may echo the prompt.
func aiError(err error) error {
	switch {
	case errors.Is(err, ai.ErrInvalidQuestion), errors.Is(err, ai.ErrNoData),
		errors.Is(err, ai.ErrUnanswerable), errors.Is(err, ai.ErrBadReply):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ai.ErrProvider):
		return clientError(http.StatusBadGateway, "The AI provider could not answer. Try again later or ask an administrator to check it.")
	}
	return err
}

// aiCatalog describes the fields the caller may query to the assistant.
func (s *Server) aiCatalog(ctx context.Context) (*ai.Catalog, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	if s.deps.DataSources == nil {
		return nil, errNoSemantic
	}
	p, err := st.Project(ctx)
	if err != nil {
		return nil, err
	}
	// Describe only models on data sources the caller may view; Filter does
	// not audit a denial, which would only be noise here.
	srcs, err := s.deps.DataSources.List(ctx)
	if err != nil {
		return nil, dataSourceError(err)
	}
	ids := make([]uuid.UUID, 0, len(srcs))
	for _, src := range srcs {
		ids = append(ids, src.ID)
	}
	viewable, err := s.checker().Filter(ctx, authz.LevelView, dataSourceResource, ids)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, src := range srcs {
		if slices.Contains(viewable, src.ID) {
			allowed[src.Name] = true
		}
	}
	cat := ai.BuildCatalog(p, func(ds string) bool { return allowed[ds] })
	return cat, nil
}

// ExplainAiResults implements gen.StrictServerInterface.
func (s *Server) ExplainAiResults(ctx context.Context, r gen.ExplainAiResultsRequestObject) (gen.ExplainAiResultsResponseObject, error) {
	if s.deps.AI == nil || !s.deps.AI.ShareData {
		return nil, errAIDisabled
	}
	user, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, authz.ErrUnauthenticated
	}
	if !s.aiLimit.allow(user.ID.String(), time.Now()) {
		return nil, clientError(http.StatusTooManyRequests, "Too many questions. Wait a moment and try again.")
	}
	if n := len(r.Body.Items); n == 0 || n > ai.MaxExplainTables {
		return nil, clientError(http.StatusUnprocessableEntity, "Send between 1 and 12 queries.")
	}
	cat, err := s.aiCatalog(ctx)
	if err != nil {
		return nil, err
	}
	tables := make([]ai.Table, 0, len(r.Body.Items))
	for _, it := range r.Body.Items {
		q, err := queryFromAPI(it.Query)
		if err != nil {
			return nil, err
		}
		q, err = ai.CheckExplainQuery(q, cat)
		if err != nil {
			return nil, aiError(err)
		}
		// Running through the normal path applies the data source grant and
		// the caller's row and column policies, and audits the query.
		req, err := s.semanticRequestFor(ctx, q)
		if err != nil {
			return nil, err
		}
		x, err := s.deps.Queries.Run(ctx, s.principal(ctx), req)
		if err != nil {
			return nil, queryError(err)
		}
		t, err := aiTable(ctx, x, it.Title)
		if err != nil {
			return nil, queryError(err)
		}
		tables = append(tables, t)
	}
	actor := audit.Actor{Type: audit.ActorUser, ID: user.ID.String(), Name: user.Email}
	sum, err := s.deps.AI.Explain(ctx, actor, deref(r.Body.Title), tables)
	if err != nil {
		return nil, aiError(err)
	}
	rows := 0
	for _, t := range tables {
		rows += len(t.Rows)
	}
	return gen.ExplainAiResults200JSONResponse{Summary: sum.Text, Provider: sum.Provider, RowsShared: rows}, nil
}

// aiTable reads the first rows of x, closes it and returns them in the form
// the assistant sends.
func aiTable(ctx context.Context, x *query.Execution, title string) (ai.Table, error) {
	defer func() { _ = x.Close(ctx) }()
	cols := query.Columns(x.Schema())
	data := make([][]any, len(cols))
	for i := range data {
		data[i] = []any{}
	}
	for x.Stream.Next() {
		data = query.AppendColumns(data, x.Stream.RecordBatch())
		if len(data) > 0 && len(data[0]) >= ai.MaxExplainRows {
			break
		}
	}
	if err := x.Stream.Err(); err != nil {
		return ai.Table{}, err
	}
	t := ai.Table{Title: title, Truncated: x.Stream.Truncated(), TotalRows: x.Rows()}
	for _, c := range cols {
		t.Columns = append(t.Columns, c.Name)
	}
	n := 0
	if len(data) > 0 {
		n = min(len(data[0]), ai.MaxExplainRows)
	}
	for i := range n {
		row := make([]any, len(data))
		for j := range data {
			row[j] = data[j][i]
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}
