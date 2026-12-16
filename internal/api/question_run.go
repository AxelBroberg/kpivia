// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
)

// storedQuestionSQL returns the SQL of a stored question definition.
func storedQuestionSQL(definition json.RawMessage) (sqlText, bool) {
	var t sqlText
	if json.Unmarshal(definition, &t) != nil || t.Kind != "sql" {
		return sqlText{}, false
	}
	return t, true
}

// requireQuestionSQLAuthoring checks that the caller may store the SQL of a
// question that is new or changed compared to prev (nil for a new question).
// Viewers run stored SQL without query.sql, so saving it needs the permission
// it would otherwise take to run it.
func (s *Server) requireQuestionSQLAuthoring(ctx context.Context, next, prev json.RawMessage) error {
	t, ok := storedQuestionSQL(next)
	if !ok {
		return nil
	}
	if before, ok := storedQuestionSQL(prev); ok && before == t {
		return nil
	}
	return s.checker().Require(ctx, authz.QuerySQL)
}

// questionResult writes a question's result as a QueryResult.
type questionResult struct{ jsonResult }

func (r questionResult) VisitRunQuestionResponse(w http.ResponseWriter) error {
	return r.VisitRunQueryResponse(w)
}

// RunQuestion implements gen.StrictServerInterface. The query comes from the
// saved question and never from the request, so the permission to read the
// question is enough to see its data, limited by the caller's own data source
// access and data policies (ADR-0007).
func (s *Server) RunQuestion(ctx context.Context, req gen.RunQuestionRequestObject) (gen.RunQuestionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	// GetItem needs view access to the question.
	item, err := svc.GetItem(ctx, content.KindQuestion, req.QuestionId)
	if err != nil {
		return nil, contentError(err)
	}
	var r query.Request
	if t, ok := storedQuestionSQL(item.Definition); ok {
		if s.deps.Queries == nil {
			return nil, errNoQueries
		}
		id, err := uuid.Parse(t.DataSourceID)
		if err != nil || t.SQL == "" {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored question is incomplete.")
		}
		if err := s.requireDataSource(ctx, authz.LevelView, id); err != nil {
			return nil, err
		}
		r = query.Request{DataSourceID: id, SQL: t.SQL}
	} else {
		var d struct {
			Query json.RawMessage `json:"query"`
		}
		var sq gen.SemanticQuery
		if json.Unmarshal(item.Definition, &d) != nil || json.Unmarshal(d.Query, &sq) != nil {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored question is not a semantic query.")
		}
		r, err = s.semanticRequest(ctx, sq)
		if err != nil {
			return nil, err
		}
	}
	if b := req.Body; b != nil {
		switch deref(b.Cache) {
		case gen.RunQuestionRequestCacheRefresh:
			r.Cache = query.CacheRefresh
		case gen.RunQuestionRequestCacheBypass:
			r.Cache = query.CacheBypass
		case "", gen.RunQuestionRequestCacheUse:
		default:
			return nil, clientError(http.StatusBadRequest, "cache must be use, refresh or bypass.")
		}
		if b.QueryId != nil {
			r.ID = *b.QueryId
		}
	}
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
	if err != nil {
		return nil, queryError(err)
	}
	return questionResult{jsonResult{x: x, ctx: ctx}}, nil
}
