// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package extract

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/extract/queries"
)

// Candidate is a promoted extract that query routing may serve from.
type Candidate struct {
	ExtractID    uuid.UUID
	GenerationID uuid.UUID
	// Generation numbers the extract's generations from 1.
	Generation int64
	// RefreshedAt is when the generation started reading the source.
	RefreshedAt  time.Time
	MaxStaleness time.Duration
	// Kind is "table" or "model".
	Kind         string
	SourceSchema string
	SourceTable  string
	ModelID      *uuid.UUID
	ModelName    string
	// Columns are the extracted columns; empty means every column.
	Columns []string
	// Filtered extracts hold a subset of the rows.
	Filtered bool
}

// Routing is what the planner needs to know about one data source.
type Routing struct {
	// DataSourceMode is the mode of the data source (live when unset).
	DataSourceMode string
	// ModelModes maps model names to their own mode, which wins.
	ModelModes map[string]string
	Candidates []Candidate
}

// ModeFor returns the effective mode for a model.
func (r Routing) ModeFor(model string) string {
	if m, ok := r.ModelModes[model]; ok {
		return m
	}
	if r.DataSourceMode == "" {
		return ModeLive
	}
	return r.DataSourceMode
}

// Routing returns the extracts and modes of a data source. It is server-side
// plumbing for query routing: the caller has already checked that the user
// may query the data source.
func (s *Service) Routing(ctx context.Context, dataSourceID uuid.UUID, dataSourceName string) (Routing, error) {
	out := Routing{ModelModes: map[string]string{}}
	scopes, err := s.q.ListModeScopes(ctx, queries.ListModeScopesParams{ScopeID: dataSourceID, Lower: dataSourceName})
	if err != nil {
		return Routing{}, err
	}
	for _, m := range scopes {
		if m.ScopeKind == ScopeDataSource {
			out.DataSourceMode = m.Mode
		} else {
			out.ModelModes[m.ModelName] = m.Mode
		}
	}
	if out.DataSourceMode == "" && len(out.ModelModes) == 0 {
		return out, nil // nothing opted in: skip the candidate lookup
	}
	rows, err := s.q.ListServable(ctx, dataSourceID)
	if err != nil {
		return Routing{}, err
	}
	for _, r := range rows {
		c := Candidate{
			ExtractID: r.ID, GenerationID: r.GenerationID, Generation: r.GenerationSeq,
			RefreshedAt: r.RefreshedAt, MaxStaleness: time.Duration(r.MaxStalenessSeconds) * time.Second,
			Kind: r.SourceKind, SourceSchema: r.SourceSchema, SourceTable: r.SourceTable, ModelID: r.ModelID,
			Columns: columnsOf(r), Filtered: strings.TrimSpace(r.Filter) != "",
		}
		if r.ModelName != nil {
			c.ModelName = *r.ModelName
		}
		out.Candidates = append(out.Candidates, c)
	}
	return out, nil
}

// columnsOf returns what the generation holds: the columns it recorded, else
// the definition's selection (empty: all).
func columnsOf(r queries.ListServableRow) []string {
	if len(r.StoredColumns) > 0 {
		return r.StoredColumns
	}
	return r.Columns
}

// TouchUsed records that an extract served a query (for idle retention).
func (s *Service) TouchUsed(ctx context.Context, id uuid.UUID) error {
	return s.q.TouchUsed(ctx, id)
}

// EraseScope names data that was erased at the source.
type EraseScope struct {
	DataSourceID uuid.UUID
	// Schema and Table narrow the erasure to one source table; both empty
	// means every extract of the data source. Extracts of semantic models
	// are always included, since a model may read any table.
	Schema string
	Table  string
}

// Erase propagates an erasure at the source (GDPR, issue #57) to the
// extracts: each affected extract stops serving at once, a full refresh is
// queued, and when it has replaced the data the previous generations are
// destroyed without a grace period (keys first). Until then queries for the
// extract run on the source. It returns the extracts affected.
func (s *Service) Erase(ctx context.Context, sc EraseScope) ([]uuid.UUID, error) {
	if err := s.requireManage(ctx, sc.DataSourceID); err != nil {
		return nil, err
	}
	if !s.deps.Enabled {
		return nil, nil // no extract storage, so no copies
	}
	var ids []uuid.UUID
	err := s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		var err error
		ids, err = q.RequestErase(ctx, queries.RequestEraseParams{
			Now: s.deps.Now(), DataSourceID: sc.DataSourceID, SourceTable: sc.Table, SourceSchema: sc.Schema,
		})
		if err != nil {
			return err
		}
		for _, id := range ids {
			if s.jobs != nil {
				if _, err := s.jobs.InsertTx(ctx, tx, RefreshArgs{ExtractID: id}, nil); err != nil {
					return err
				}
			}
			if err := s.record(ctx, tx, "extract.erase.request", id, map[string]any{"schema": sc.Schema, "table": sc.Table}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, mapDB(err)
	}
	return ids, nil
}

// PurgeData destroys all stored data of an extract now and pauses it; the
// definition stays. Resume it to build a fresh copy.
func (s *Service) PurgeData(ctx context.Context, id uuid.UUID) (Extract, error) {
	cur, err := s.q.GetDefinition(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Extract{}, ErrNotFound
	}
	if err != nil {
		return Extract{}, err
	}
	if err := s.requireManage(ctx, cur.DataSourceID); err != nil {
		return Extract{}, err
	}
	if s.deps.Purger != nil {
		if err := s.deps.Purger.Purge(ctx, id); err != nil {
			return Extract{}, fmt.Errorf("destroy extract generations: %w", err)
		}
	}
	err = s.inTx(ctx, func(tx pgx.Tx, q *queries.Queries) error {
		if err := q.DisableDefinition(ctx, queries.DisableDefinitionParams{ID: id, LastError: "data purged by an administrator"}); err != nil {
			return err
		}
		return s.record(ctx, tx, "extract.purge", id, nil)
	})
	if err != nil {
		return Extract{}, mapDB(err)
	}
	return s.Get(ctx, id)
}
