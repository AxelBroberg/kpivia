// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// SemanticRunner runs saved semantic questions for the scheduler. It takes
// the same path as the semantic query endpoint: the subject in ctx must be
// able to view the data source and the compiled SQL carries that subject's
// row and column policies, so a recipient never sees more than their own
// query would show.
type SemanticRunner struct{ s *Server }

// NewSemanticRunner builds a SemanticRunner from the same dependencies as
// the API server.
func NewSemanticRunner(d Deps) SemanticRunner { return SemanticRunner{s: NewServer(d)} }

func (r SemanticRunner) request(ctx context.Context, q content.Item) (query.Request, error) {
	var d struct {
		Kind  string          `json:"kind"`
		Query json.RawMessage `json:"query"`
	}
	if err := json.Unmarshal(q.Definition, &d); err != nil {
		return query.Request{}, fmt.Errorf("schedule: question definition: %w", err)
	}
	if d.Kind != content.QuestionSemantic {
		return query.Request{}, schedule.ErrUnsupported
	}
	var sq gen.SemanticQuery
	if err := json.Unmarshal(d.Query, &sq); err != nil {
		return query.Request{}, fmt.Errorf("schedule: semantic query: %w", err)
	}
	return r.s.semanticRequest(ctx, sq)
}

// Run implements schedule.Runner.
func (r SemanticRunner) Run(ctx context.Context, q content.Item, maxRows int64) (*schedule.Table, error) {
	req, err := r.request(ctx, q)
	if err != nil {
		return nil, err
	}
	req.MaxRows = maxRows
	x, err := r.s.deps.Queries.Run(ctx, r.s.principal(ctx), req)
	if err != nil {
		return nil, err
	}
	tbl, err := schedule.CollectTable(ctx, x)
	if err == nil {
		r.s.annotateColumns(ctx, tbl)
	}
	return tbl, err
}

// Warm implements schedule.Warmer.
func (r SemanticRunner) Warm(ctx context.Context, q content.Item, ttl time.Duration) error {
	req, err := r.request(ctx, q)
	if err != nil {
		return err
	}
	req.Cache, req.CacheTTL = query.CacheRefresh, ttl
	x, err := r.s.deps.Queries.Run(ctx, r.s.principal(ctx), req)
	if err != nil {
		return err
	}
	return schedule.Drain(ctx, x)
}
