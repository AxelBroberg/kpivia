// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/extract/route"
	extractstore "github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	semstore "github.com/AxelBroberg/kpivia/internal/semantic/store"
)

// newExtracts wires extract definitions and, when KPIVIA_EXTRACTS_DIR is
// set, the generation store. Builds without DuckDB (no cgo) log that
// extracts are unavailable and keep running live. A store that cannot
// start for any other reason, for example encryption that does not work,
// stops the server instead of storing data unprotected.
func (a *App) newExtracts() error {
	if a.DB == nil || a.Authz == nil {
		return nil
	}
	c := a.Config.Extracts
	deps := extract.Deps{DB: a.DB, Checker: a.Authz, Subject: a.subject, Audit: a.Audit, Encryption: c.Encryption}
	if c.Dir != "" && a.Crypto != nil {
		rec, ok := a.Audit.(audit.TxRecorder)
		if !ok {
			rec = audit.Nop{}
		}
		m, err := extractstore.New(extractstore.Config{
			Dir: c.Dir, QuotaBytes: int64(c.QuotaMB) << 20, MaxExtractBytes: int64(c.MaxExtractMB) << 20,
			MemoryLimitMB: c.MemoryLimitMB, Threads: c.Threads, MinFreeBytes: int64(c.MinFreeMB) << 20,
			Grace: c.Grace, StagingTimeout: 24 * time.Hour, Encryption: c.Encryption, ExtensionDir: c.ExtensionDir,
		}, a.DB, a.Crypto, rec)
		switch {
		case errors.Is(err, extractstore.ErrUnavailable):
			a.Logger.Warn("extracts are disabled: " + err.Error())
		case err != nil:
			return fmt.Errorf("extracts: %w", err)
		default:
			a.Extracts = m
			a.closers = append(a.closers, m.Close)
			deps.Enabled = true
			deps.Purger = m
			deps.Usage = func(ctx context.Context) (int64, int64, error) {
				u, err := m.Usage(ctx)
				return u.TotalBytes, u.QuotaBytes, err
			}
		}
	}
	a.ExtractDefs = extract.New(deps)
	if a.Extracts != nil && a.DataSources != nil && a.Semantic != nil {
		sem := a.Semantic
		r := extract.NewRefresher(extract.RefresherDeps{
			DB: a.DB, Audit: a.Audit, Sources: a.DataSources, Generations: a.Extracts,
			Models: func(ctx context.Context, id uuid.UUID) (*semantic.Model, error) {
				m, err := sem.Get(ctx, id)
				return m.Model, err
			},
			Protected: func(ctx context.Context, src extract.SourceRef) ([]string, error) {
				return deniedColumns(ctx, sem, src)
			},
			Config: extract.RefreshConfig{
				MaxAge:  c.MaxAge,
				Timeout: c.RefreshTimeout, MaxConcurrentPerSource: c.MaxConcurrentPerSource,
				RowsPerSecond: c.MaxRowsPerSecond, MaxShrinkPercent: c.MaxShrinkPercent,
			},
		})
		extract.RegisterJobs(a.jobRegistry, r)
	}
	return nil
}

// extractRouter returns the query router, or nil when extracts are not
// available (then every query runs live).
func (a *App) extractRouter() *route.Router {
	if a.Extracts == nil || a.ExtractDefs == nil {
		return nil
	}
	return &route.Router{Lookup: a.ExtractDefs, Opener: a.Extracts, Logger: a.Logger}
}

// deniedColumns returns the source columns that column policies deny to
// everyone for what an extract reads, so they are never extracted.
func deniedColumns(ctx context.Context, sem *semstore.Store, src extract.SourceRef) ([]string, error) {
	pol, err := sem.Policies(ctx)
	if err != nil {
		return nil, err
	}
	if pol.Set == nil || len(pol.Set.Columns) == 0 {
		return nil, nil
	}
	var models []*semantic.Model
	if src.Kind == extract.SourceModel && src.ModelID != nil {
		m, err := sem.Get(ctx, *src.ModelID)
		if err != nil {
			return nil, err
		}
		models = append(models, m.Model)
	} else {
		proj, err := sem.Project(ctx)
		if err != nil {
			return nil, err
		}
		for _, m := range proj.Models {
			if m.Table != nil && m.SQL == "" && strings.EqualFold(m.Table.Name, src.Table) && strings.EqualFold(m.Table.Schema, src.Schema) {
				models = append(models, m)
			}
		}
	}
	var out []string
	for _, m := range models {
		out = append(out, semantic.DeniedForEveryone(pol.Set, m)...)
	}
	return out, nil
}
