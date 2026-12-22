// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/query/setop"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Combined queries (ADR-0029). A stored query of kind "combine" names two
// other stored semantic queries of the document and a set operation. Nothing
// is compiled across them: each operand runs through the normal stored-query
// path as the caller, so data source access, row and column policies,
// prompts, page filters and drills apply to each exactly as when it is run
// alone, and the finished rows are combined here in memory.

// storedPart is the finished result of a stored query (or a combination).
type storedPart struct {
	columns   []query.Column
	data      [][]any
	truncated bool
	cached    bool
	duration  time.Duration
	id        uuid.UUID
}

func (p *storedPart) types() []string {
	t := make([]string, len(p.columns))
	for i, c := range p.columns {
		t[i] = c.Type
	}
	return t
}

func (p *storedPart) table() *schedule.Table {
	rows := int64(0)
	if len(p.data) > 0 {
		rows = int64(len(p.data[0]))
	}
	return &schedule.Table{Columns: p.columns, Data: p.data, Rows: rows, Truncated: p.truncated}
}

// operandRunner runs one ordinary stored query as the caller.
type operandRunner func(stored storedDocQuery) (*storedPart, error)

// combineStored runs the combination stored by running each operand with run
// and combining the rows, up to maxRows. A combination of combinations is
// resolved the same way, down to MaxCombineDepth.
func combineStored(definition json.RawMessage, stored storedDocQuery, run operandRunner, maxRows, depth int) (*storedPart, error) {
	c, ok := content.ParseCombination(stored.Query)
	if !ok {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a combined query.")
	}
	if depth > content.MaxCombineDepth {
		return nil, clientError(http.StatusUnprocessableEntity, "Combined queries are nested too deeply.")
	}
	op := setop.Op(c.Op)
	if !op.Valid() {
		return nil, clientError(http.StatusUnprocessableEntity, "The combined query has an unknown operation.")
	}
	var parts [2]*storedPart
	for i, id := range []string{c.Left, c.Right} {
		operand := findStoredQuery(definition, id)
		if operand == nil {
			return nil, clientError(http.StatusUnprocessableEntity, "The combined query refers to a query the document does not have.")
		}
		var err error
		if _, nested := content.ParseCombination(operand.Query); nested {
			parts[i], err = combineStored(definition, *operand, run, maxRows, depth+1)
		} else if _, isSQL := storedSQL(*operand); isSQL {
			// Statements are never combined: the saved document cannot hold
			// this, and an older one is refused here as well.
			err = clientError(http.StatusUnprocessableEntity, "A combined query takes semantic queries, not SQL.")
		} else {
			parts[i], err = run(*operand)
		}
		if err != nil {
			return nil, err
		}
	}
	l, r := parts[0], parts[1]
	out, err := setop.Combine(op,
		setop.Input{Types: l.types(), Data: l.data, Truncated: l.truncated},
		setop.Input{Types: r.types(), Data: r.data, Truncated: r.truncated}, maxRows)
	if err != nil {
		if errors.Is(err, setop.ErrShape) {
			return nil, clientError(http.StatusUnprocessableEntity, "The operands of the combined query do not return the same columns: "+err.Error())
		}
		return nil, err
	}
	// The columns are those of the left operand, with the common types.
	cols := make([]query.Column, len(l.columns))
	copy(cols, l.columns)
	for i := range cols {
		cols[i].Type = out.Types[i]
	}
	return &storedPart{
		columns: cols, data: out.Data, truncated: out.Truncated,
		cached: l.cached && r.cached, duration: l.duration + r.duration, id: l.id,
	}, nil
}

// storedOperandRunner runs ordinary stored queries of the document as the
// caller, with the request's prompt answers, page filters and drill. The
// client's query id (to cancel by) goes to the first operand only.
func (s *Server) storedOperandRunner(ctx context.Context, item content.Item, given []promptAnswer, page []pageCondition, drill *drillRequest, cache query.CacheMode, maxRows int64, id uuid.UUID) operandRunner {
	return func(stored storedDocQuery) (*storedPart, error) {
		r, err := s.storedQueryRequest(ctx, item, stored, given, page, drill)
		if err != nil {
			return nil, err
		}
		r.Cache, r.MaxRows = cache, maxRows
		if id != uuid.Nil {
			r.ID, id = id, uuid.Nil
		}
		x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
		if err != nil {
			return nil, queryError(err)
		}
		cached, qid, started := x.Cached, x.ID, time.Now()
		tbl, err := schedule.CollectTable(ctx, x)
		if err != nil {
			return nil, queryError(err)
		}
		return &storedPart{columns: tbl.Columns, data: tbl.Data, truncated: tbl.Truncated, cached: cached, duration: time.Since(started), id: qid}, nil
	}
}

// combinedResult writes a combined query's result as a QueryResult.
type combinedResult struct {
	part *storedPart
	meta map[string]fieldMeta
}

func (c combinedResult) VisitRunDocumentQueryResponse(w http.ResponseWriter) error {
	p := c.part
	extendDeadline(w)
	cols := make([]resultColumn, len(p.columns))
	for i, col := range p.columns {
		cols[i] = resultColumn{Name: col.Name, Type: col.Type, Timezone: col.Timezone}
		if m, ok := c.meta[col.Name]; ok {
			cols[i].Label = m.label
			if m.format != "" || m.combine != "" {
				cols[i].Semantic = &columnSemantic{Format: m.format, Combine: m.combine}
			}
		}
	}
	rows := int64(0)
	if len(p.data) > 0 {
		rows = int64(len(p.data[0]))
	}
	res := resultJSON{
		QueryID: p.id.String(), Columns: cols, Data: p.data, RowCount: rows, Truncated: p.truncated,
		DurationMs: p.duration.Milliseconds(), Cached: p.cached,
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(res)
}

// maxCombinedRows is the engine's row cap, which also caps a combined result.
const maxCombinedRows = semantic.DefaultMaxRows
