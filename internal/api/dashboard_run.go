// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Limits of the values a viewer sends with a card run.
const (
	maxFilterValueLen = 1000
	maxFilterValues   = 1000
)

// storedDashboard is the part of a dashboard definition a card run needs.
type storedDashboard struct {
	Cards []struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		QuestionID string `json:"questionId"`
	} `json:"cards"`
	Filters []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Op       string `json:"op"`
		Mappings []struct {
			ModelID string `json:"modelId"`
			Field   string `json:"field"`
		} `json:"mappings"`
	} `json:"filters"`
	Parameters []struct {
		ID      string   `json:"id"`
		Key     string   `json:"key"`
		Default float64  `json:"default"`
		Min     *float64 `json:"min"`
		Max     *float64 `json:"max"`
	} `json:"parameters"`
}

// dashboardResult writes a dashboard card's result as a QueryResult.
type dashboardResult struct{ jsonResult }

func (r dashboardResult) VisitRunDashboardCardResponse(w http.ResponseWriter) error {
	return r.VisitRunQueryResponse(w)
}

// RunDashboardCard implements gen.StrictServerInterface. The card, its
// question and the dashboard's filter and parameter definitions come from
// storage; the request only carries the values the viewer chose, so the
// permission to read the dashboard is enough to see its data, limited by the
// caller's own access to the question and data source and by their data
// policies (ADR-0007). It mirrors what the dashboard page did through the
// ad hoc endpoints, which needed query.builder.
func (s *Server) RunDashboardCard(ctx context.Context, req gen.RunDashboardCardRequestObject) (gen.RunDashboardCardResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	// GetItem needs view access to the dashboard.
	item, err := svc.GetItem(ctx, content.KindDashboard, req.DashboardId)
	if err != nil {
		return nil, contentError(err)
	}
	var dash storedDashboard
	if err := json.Unmarshal(item.Definition, &dash); err != nil {
		return nil, fmt.Errorf("stored dashboard definition: %w", err)
	}
	questionID := ""
	for _, c := range dash.Cards {
		if c.ID == req.CardId && c.Type == content.CardQuestion {
			questionID = c.QuestionID
			break
		}
	}
	qid, perr := uuid.Parse(questionID)
	if perr != nil {
		return nil, clientError(http.StatusNotFound, "The dashboard has no such question card.")
	}
	// The viewer needs access to the question itself, as when opening it from
	// the questions API: a dashboard never shares a question (ADR-0009).
	qi, err := svc.GetItem(ctx, content.KindQuestion, qid)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.QuestionDefinition
	if err := json.Unmarshal(qi.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored question definition: %w", err)
	}
	body := req.Body
	if body == nil {
		body = &gen.RunDashboardCardRequest{}
	}
	var r query.Request
	var meta map[string][2]string
	switch def.Kind {
	case gen.QuestionDefinitionKind(content.QuestionSQL):
		if s.deps.Queries == nil {
			return nil, errNoQueries
		}
		if def.DataSourceId == nil || deref(def.Sql) == "" {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored question is incomplete.")
		}
		if err := s.requireDataSource(ctx, authz.LevelView, *def.DataSourceId); err != nil {
			return nil, err
		}
		r = query.Request{DataSourceID: *def.DataSourceId, SQL: *def.Sql}
	case gen.QuestionDefinitionKind(content.QuestionSemantic):
		q, err := s.dashboardSemanticQuery(def, dash, body)
		if err != nil {
			return nil, err
		}
		r, err = s.semanticRequestFor(ctx, q)
		if err != nil {
			return nil, err
		}
		meta = s.columnMeta(ctx)
	default:
		return nil, clientError(http.StatusUnprocessableEntity, "The stored question has an unsupported kind.")
	}
	switch deref(body.Cache) {
	case gen.RunDashboardCardRequestCacheRefresh:
		r.Cache = query.CacheRefresh
	case gen.RunDashboardCardRequestCacheBypass:
		r.Cache = query.CacheBypass
	case "", gen.RunDashboardCardRequestCacheUse:
	default:
		return nil, clientError(http.StatusBadRequest, "cache must be use, refresh or bypass.")
	}
	if body.QueryId != nil {
		r.ID = *body.QueryId
	}
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
	if err != nil {
		return nil, queryError(err)
	}
	return dashboardResult{jsonResult{x: x, ctx: ctx, meta: meta}}, nil
}

// dashboardSemanticQuery is the stored semantic query of a question with the
// viewer's filter and parameter values applied: filters that map a field of
// the question's model, and parameters of models the query reads.
func (s *Server) dashboardSemanticQuery(def gen.QuestionDefinition, dash storedDashboard, body *gen.RunDashboardCardRequest) (*semantic.Query, error) {
	if def.ModelId == nil || def.Query == nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored question is incomplete.")
	}
	raw, err := json.Marshal(*def.Query)
	var sq gen.SemanticQuery
	if err != nil || json.Unmarshal(raw, &sq) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	q, err := queryFromAPI(sq)
	if err != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}

	seen := map[string]bool{}
	for _, in := range deref(body.Filters) {
		if seen[in.Id] {
			return nil, clientError(http.StatusBadRequest, "A filter is given twice.")
		}
		seen[in.Id] = true
		idx := -1
		for i, f := range dash.Filters {
			if f.ID == in.Id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, clientError(http.StatusBadRequest, "The dashboard has no such filter.")
		}
		f := dash.Filters[idx]
		vals, err := checkFilterValues(f.Type, f.Op, in.Values)
		if err != nil {
			return nil, err
		}
		for _, m := range f.Mappings {
			if strings.EqualFold(m.ModelID, def.ModelId.String()) {
				q.Filters = append(q.Filters, &semantic.QueryFilter{Field: m.Field, Op: semantic.FilterOp(f.Op), Values: vals})
				break
			}
		}
	}

	models := queryModels(q)
	seen = map[string]bool{}
	for _, in := range deref(body.Parameters) {
		if seen[in.Id] {
			return nil, clientError(http.StatusBadRequest, "A parameter is given twice.")
		}
		seen[in.Id] = true
		var found bool
		for _, p := range dash.Parameters {
			if p.ID != in.Id {
				continue
			}
			found = true
			v := float64(in.Value)
			if math.IsNaN(v) || math.IsInf(v, 0) || (p.Min != nil && v < *p.Min) || (p.Max != nil && v > *p.Max) {
				return nil, clientError(http.StatusBadRequest, "A parameter value is outside the range the dashboard allows.")
			}
			model, _, _ := strings.Cut(p.Key, ".")
			// Only a changed value is sent on, so an untouched dashboard
			// shares cache entries with the question itself.
			if models[model] && v != p.Default {
				if q.Parameters == nil {
					q.Parameters = map[string]any{}
				}
				q.Parameters[p.Key] = v
			}
		}
		if !found {
			return nil, clientError(http.StatusBadRequest, "The dashboard has no such parameter.")
		}
	}
	return q, nil
}

// queryModels are the models a semantic query reads.
func queryModels(q *semantic.Query) map[string]bool {
	out := map[string]bool{}
	add := func(ref string) {
		m, _, _ := strings.Cut(ref, ".")
		out[m] = true
	}
	for _, m := range q.Measures {
		add(m)
	}
	for _, d := range q.Dimensions {
		add(d.Field)
	}
	for _, f := range q.AllFilters() {
		add(f.Field)
	}
	for _, sg := range q.Segments {
		add(sg)
	}
	for _, so := range q.Sort {
		add(so.Field)
	}
	return out
}

// checkFilterValues checks the values of a filter widget against its declared
// type and operator and returns them in the form the semantic query takes.
func checkFilterValues(typ, op string, in []json.RawMessage) ([]any, error) {
	bad := func(msg string) error { return clientError(http.StatusBadRequest, msg) }
	switch op {
	case "between":
		if len(in) != 2 {
			return nil, bad("A between filter takes exactly two values.")
		}
	case "in", "not_in":
		if len(in) < 1 || len(in) > maxFilterValues {
			return nil, bad("A list filter takes between 1 and 1000 values.")
		}
	default:
		if len(in) != 1 {
			return nil, bad("This filter takes exactly one value.")
		}
	}
	vals, err := values(&in)
	if err != nil {
		return nil, err
	}
	for _, v := range vals {
		switch typ {
		case "number":
			n, ok := v.(json.Number)
			if !ok {
				return nil, bad("A number filter takes numbers.")
			}
			if f, err := strconv.ParseFloat(n.String(), 64); err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, bad("A number filter takes finite numbers.")
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return nil, bad("A boolean filter takes true or false.")
			}
		case "date":
			str, ok := v.(string)
			if !ok || !validDate(str) {
				return nil, bad("A date filter takes dates as YYYY-MM-DD or RFC 3339.")
			}
		default:
			str, ok := v.(string)
			if !ok || len(str) > maxFilterValueLen {
				return nil, bad("A text filter takes text of at most 1000 characters.")
			}
		}
	}
	return vals, nil
}

func validDate(s string) bool {
	for _, layout := range []string{"2006-01-02", time.RFC3339, time.RFC3339Nano} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// requireQuestionSQLAuthoring checks that the caller may store the SQL of a
// question that is new or changed compared to prev (nil for a new question).
// Viewers run a dashboard's SQL questions without query.sql, so saving SQL
// needs the permission it would otherwise take to run it: only people who
// could run the statement themselves can put it in front of others.
func (s *Server) requireQuestionSQLAuthoring(ctx context.Context, next, prev json.RawMessage) error {
	var n, p sqlText
	if json.Unmarshal(next, &n) != nil || n.Kind != "sql" {
		return nil
	}
	if json.Unmarshal(prev, &p) == nil && p.Kind == "sql" && p == n {
		return nil
	}
	return s.checker().Require(ctx, authz.QuerySQL)
}
