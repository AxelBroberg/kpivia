// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/query"
)

var errNoQueries = clientError(http.StatusServiceUnavailable, "Queries need the metadata database.")

// writeSlack extends the response write deadline while a result streams,
// so long queries are bounded by their statement timeout rather than the
// server's write timeout.
const writeSlack = 2 * time.Minute

// dataSourceResource is the authz resource type of a data source.
const dataSourceResource = "datasource"

// requireDataSource checks that the caller holds level on the data source.
// Admins pass; everyone else needs a grant on it (directly or through a
// group), so the query.sql permission alone does not open every source.
func (s *Server) requireDataSource(ctx context.Context, level authz.Level, id uuid.UUID) error {
	return s.checker().RequireResource(ctx, level, authz.Resource{Type: dataSourceResource, ID: id})
}

// checker returns the configured Checker, or one that denies everything.
func (s *Server) checker() authz.Checker {
	if s.deps.Authz != nil {
		return s.deps.Authz
	}
	return denyAll{}
}

func (s *Server) principal(ctx context.Context) query.Principal {
	if s.deps.Principal != nil {
		return s.deps.Principal(ctx)
	}
	return query.Principal{Key: "anonymous"}
}

// queryError maps engine and source errors onto problem responses. Errors
// from the database describe the caller's own SQL and are shown to them.
func queryError(err error) error {
	var he *httpError
	switch {
	case errors.As(err, &he):
		return err
	case errors.Is(err, query.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, sources.ErrNotFound):
		return clientError(http.StatusNotFound, "Data source not found.")
	case errors.Is(err, query.ErrDuplicateID):
		return clientError(http.StatusConflict, "A query with this ID is already running.")
	case errors.Is(err, query.ErrBusy), errors.Is(err, datasource.ErrBusy):
		return clientError(http.StatusTooManyRequests, "Too many queries are running; try again shortly.")
	case errors.Is(err, datasource.ErrTimeout):
		return clientError(http.StatusGatewayTimeout, "The query exceeded the data source's statement timeout.")
	case errors.Is(err, datasource.ErrEgressDenied):
		return clientError(http.StatusUnprocessableEntity, "The data source's address is not allowed by the server's egress policy.")
	case errors.Is(err, context.Canceled):
		return clientError(http.StatusConflict, "The query was cancelled.")
	case errors.Is(err, datasource.ErrInvalidConfig):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	}
	// Anything else came from the data source while running the statement.
	return clientError(http.StatusUnprocessableEntity, "The data source rejected the query: "+err.Error())
}

// RunQuery implements gen.StrictServerInterface.
func (s *Server) RunQuery(ctx context.Context, req gen.RunQueryRequestObject) (gen.RunQueryResponseObject, error) {
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	body := req.Body
	if err := s.requireDataSource(ctx, authz.LevelView, body.DataSourceId); err != nil {
		return nil, err
	}
	r := query.Request{DataSourceID: body.DataSourceId, SQL: body.Sql, MaxRows: deref(body.MaxRows)}
	switch deref(body.Cache) {
	case gen.QueryRequestCacheRefresh:
		r.Cache = query.CacheRefresh
	case gen.QueryRequestCacheBypass:
		r.Cache = query.CacheBypass
	case "", gen.QueryRequestCacheUse:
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
	if deref(req.Params.Stream) {
		return &sseResult{x: x, ctx: ctx}, nil
	}
	return &jsonResult{x: x, ctx: ctx}, nil
}

// jsonResult reads the whole result and writes one QueryResult.
type jsonResult struct {
	x   *query.Execution
	ctx context.Context
	// meta gives result columns the display label and number format of their
	// semantic field, by column name; nil leaves columns plain.
	meta map[string]fieldMeta
}

type resultColumn struct {
	Name     string          `json:"name"`
	Type     string          `json:"type"`
	Timezone string          `json:"timezone,omitempty"`
	Label    string          `json:"label,omitempty"`
	Semantic *columnSemantic `json:"semantic,omitempty"`
}

type columnSemantic struct {
	Format  string `json:"format,omitempty"`
	Combine string `json:"combine,omitempty"`
}

type resultJSON struct {
	QueryID    string         `json:"queryId"`
	Columns    []resultColumn `json:"columns"`
	Data       [][]any        `json:"data"`
	RowCount   int64          `json:"rowCount"`
	Truncated  bool           `json:"truncated"`
	DurationMs int64          `json:"durationMs"`
	Cached     bool           `json:"cached"`
	CachedAt   *time.Time     `json:"cachedAt,omitempty"`
	// Freshness is set when an extract answered the query.
	Freshness *freshnessJSON `json:"freshness,omitempty"`
}

type freshnessJSON struct {
	Mode                string    `json:"mode"`
	ExtractID           string    `json:"extractId"`
	RefreshedAt         time.Time `json:"refreshedAt"`
	Generation          int64     `json:"generation"`
	MaxStalenessSeconds int64     `json:"maxStalenessSeconds"`
}

// freshnessOf describes the extract that answered x, nil for a live query.
func freshnessOf(x *query.Execution) *freshnessJSON {
	if x.Route == nil {
		return nil
	}
	return &freshnessJSON{
		Mode: "extract", ExtractID: x.Route.ExtractID.String(), RefreshedAt: x.Route.RefreshedAt.UTC(),
		Generation: x.Route.Generation, MaxStalenessSeconds: int64(x.Route.MaxStaleness / time.Second),
	}
}

// cachedAt is when a cached result was produced, nil for a fresh one.
func cachedAt(x *query.Execution) *time.Time {
	if !x.Cached {
		return nil
	}
	t := x.CachedAt.UTC()
	return &t
}

func columnsJSON(x *query.Execution, meta map[string]fieldMeta) []resultColumn {
	cols := query.Columns(x.Schema())
	out := make([]resultColumn, len(cols))
	for i, c := range cols {
		out[i] = resultColumn{Name: c.Name, Type: c.Type, Timezone: c.Timezone}
		if m, ok := meta[c.Name]; ok {
			out[i].Label = m.label
			if m.format != "" || m.combine != "" {
				out[i].Semantic = &columnSemantic{Format: m.format, Combine: m.combine}
			}
		}
	}
	return out
}

func extendDeadline(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(writeSlack))
}

func (j *jsonResult) VisitRunQueryResponse(w http.ResponseWriter) error {
	x := j.x
	defer func() { _ = x.Close(j.ctx) }()
	extendDeadline(w)
	cols := columnsJSON(x, j.meta)
	data := make([][]any, len(cols))
	for i := range data {
		data[i] = []any{}
	}
	for x.Stream.Next() {
		data = query.AppendColumns(data, x.Stream.RecordBatch())
	}
	if err := x.Stream.Err(); err != nil {
		writeQueryProblem(j.ctx, w, err)
		return nil
	}
	res := resultJSON{
		QueryID: x.ID.String(), Columns: cols, Data: data, RowCount: x.Rows(),
		Truncated: x.Stream.Truncated(), DurationMs: x.Duration().Milliseconds(),
		Cached: x.Cached, CachedAt: cachedAt(x), Freshness: freshnessOf(x),
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(res)
}

// writeQueryProblem writes err as problem+json. The request is only needed
// for the instance and request ID, which problem takes from the context.
func writeQueryProblem(ctx context.Context, w http.ResponseWriter, err error) {
	var he *httpError
	if !errors.As(queryError(err), &he) {
		he = &httpError{status: http.StatusInternalServerError}
	}
	r, _ := http.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/queries", nil)
	problem.Error(w, r, he.status, he.detail)
}

// sseResult streams the result as server-sent events.
type sseResult struct {
	x   *query.Execution
	ctx context.Context
}

func (s *sseResult) VisitRunQueryResponse(w http.ResponseWriter) error {
	x := s.x
	defer func() { _ = x.Close(s.ctx) }()
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(event string, v any) error {
		_ = rc.SetWriteDeadline(time.Now().Add(writeSlack))
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return err
		}
		return rc.Flush()
	}
	if err := send("columns", map[string]any{"queryId": x.ID.String(), "columns": columnsJSON(x, nil)}); err != nil {
		return nil // client went away; Close cancels the query
	}
	var offset int64
	for x.Stream.Next() {
		rec := x.Stream.RecordBatch()
		data := query.AppendColumns(make([][]any, rec.NumCols()), rec)
		if err := send("rows", map[string]any{"offset": offset, "data": data}); err != nil {
			return nil
		}
		offset += rec.NumRows()
	}
	if err := x.Stream.Err(); err != nil {
		var he *httpError
		if !errors.As(queryError(err), &he) {
			he = &httpError{status: http.StatusInternalServerError}
		}
		p := problem.New(he.status, he.detail)
		_ = send("error", p)
		logging.FromContext(s.ctx).InfoContext(s.ctx, "streamed query failed", "status", strconv.Itoa(he.status))
		return nil
	}
	_ = send("done", map[string]any{
		"queryId": x.ID.String(), "rowCount": x.Rows(), "truncated": x.Stream.Truncated(),
		"durationMs": x.Duration().Milliseconds(), "cached": x.Cached, "cachedAt": cachedAt(x),
		"freshness": freshnessOf(x),
	})
	return nil
}

// CancelQuery implements gen.StrictServerInterface.
func (s *Server) CancelQuery(ctx context.Context, req gen.CancelQueryRequestObject) (gen.CancelQueryResponseObject, error) {
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	if err := s.deps.Queries.Cancel(s.principal(ctx), req.QueryId); err != nil {
		if errors.Is(err, query.ErrNotFound) {
			return nil, clientError(http.StatusNotFound, "No running query with this ID.")
		}
		return nil, err
	}
	return gen.CancelQuery204Response{}, nil
}

// ListQueryHistory implements gen.StrictServerInterface.
func (s *Server) ListQueryHistory(ctx context.Context, req gen.ListQueryHistoryRequestObject) (gen.ListQueryHistoryResponseObject, error) {
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	var ds *uuid.UUID
	if req.Params.DataSourceId != nil {
		id := *req.Params.DataSourceId
		if err := s.requireDataSource(ctx, authz.LevelView, id); err != nil {
			return nil, err
		}
		ds = &id
	}
	entries, err := s.deps.Queries.History(ctx, s.principal(ctx), ds, deref(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]gen.QueryHistoryEntry, 0, len(entries))
	for _, e := range entries {
		item := gen.QueryHistoryEntry{
			Id: e.ID, DataSourceId: e.DataSourceID, Sql: e.SQL, Status: gen.QueryHistoryEntryStatus(e.Status),
			RowCount: e.Rows, Truncated: e.Truncated, DurationMs: e.Duration.Milliseconds(), StartedAt: e.StartedAt,
			Cached: e.Cached,
		}
		if e.Error != "" {
			msg := e.Error
			item.Error = &msg
		}
		items = append(items, item)
	}
	return gen.ListQueryHistory200JSONResponse{Items: items}, nil
}

// GetQueryCache implements gen.StrictServerInterface.
func (s *Server) GetQueryCache(context.Context, gen.GetQueryCacheRequestObject) (gen.GetQueryCacheResponseObject, error) {
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	st := s.deps.Queries.CacheStats()
	return gen.GetQueryCache200JSONResponse{
		Enabled: s.deps.Queries.CacheEnabled(), TtlSeconds: int64(st.TTL / time.Second),
		MemoryEntries: st.MemoryEntries, MemoryBytes: st.MemoryBytes, MemoryLimitBytes: st.MemoryLimit,
		DiskEnabled: st.DiskEnabled, DiskEntries: st.DiskEntries, DiskBytes: st.DiskBytes, DiskLimitBytes: st.DiskLimit,
		Hits: st.Hits, Misses: st.Misses,
	}, nil
}

// PurgeQueryCache implements gen.StrictServerInterface.
func (s *Server) PurgeQueryCache(ctx context.Context, req gen.PurgeQueryCacheRequestObject) (gen.PurgeQueryCacheResponseObject, error) {
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	if err := s.deps.Queries.PurgeCache(ctx, s.principal(ctx), req.Params.DataSourceId); err != nil {
		return nil, err
	}
	return gen.PurgeQueryCache204Response{}, nil
}
