package extract

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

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
			Columns: r.Columns, Filtered: strings.TrimSpace(r.Filter) != "",
		}
		if r.ModelName != nil {
			c.ModelName = *r.ModelName
		}
		out.Candidates = append(out.Candidates, c)
	}
	return out, nil
}

// TouchUsed records that an extract served a query (for idle retention).
func (s *Service) TouchUsed(ctx context.Context, id uuid.UUID) error {
	return s.q.TouchUsed(ctx, id)
}
