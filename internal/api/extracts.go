// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/extract"
)

var errNoExtracts = clientError(http.StatusServiceUnavailable, "Extracts need the metadata database.")

func (s *Server) extracts() (*extract.Service, error) {
	if s.deps.Extracts == nil {
		return nil, errNoExtracts
	}
	return s.deps.Extracts, nil
}

func extractError(err error) error {
	switch {
	case errors.Is(err, extract.ErrNotFound):
		return errNotFound
	case errors.Is(err, extract.ErrConflict):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, extract.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, authz.ErrDenied):
		return err
	}
	return err
}

func toAPIExtract(e extract.Extract) gen.Extract {
	in := e.Input
	cfg := gen.ExtractStrategyConfig{WatermarkColumn: ptrIfSet(in.StrategyCfg.WatermarkColumn)}
	if len(in.StrategyCfg.KeyColumns) > 0 {
		k := in.StrategyCfg.KeyColumns
		cfg.KeyColumns = &k
	}
	if in.StrategyCfg.LookbackSeconds > 0 {
		v := in.StrategyCfg.LookbackSeconds
		cfg.LookbackSeconds = &v
	}
	if in.StrategyCfg.FullRefreshEverySeconds > 0 {
		v := in.StrategyCfg.FullRefreshEverySeconds
		cfg.FullRefreshEverySeconds = &v
	}
	strategy := gen.ExtractStrategy(in.Strategy)
	staleness := int(in.MaxStaleness / time.Second)
	out := gen.Extract{
		Id: e.ID, DataSourceId: e.DataSourceID, Name: in.Name, SourceKind: gen.ExtractSourceKind(in.SourceKind),
		SourceSchema: ptrIfSet(in.SourceSchema), SourceTable: ptrIfSet(in.SourceTable), ModelId: in.ModelID,
		Columns: &in.Columns, Filter: ptrIfSet(in.Filter), Strategy: &strategy, StrategyConfig: &cfg,
		Cron: in.Cron, Timezone: in.Timezone, WindowStart: ptrIfSet(in.WindowStart), WindowEnd: ptrIfSet(in.WindowEnd),
		MaxStalenessSeconds: staleness, MaxRows: &in.MaxRows, MaxBytes: &in.MaxBytes, IdleRetentionDays: &in.IdleDays,
		Enabled: &in.Enabled, Version: e.Version, Status: gen.ExtractStatus(e.Status), LastError: e.LastError,
		StoredBytes: e.StoredBytes, LastRefreshAt: e.LastRefresh, NextRefreshAt: e.NextRefresh,
		RefreshRequestedAt: e.RequestedAt, LastUsedAt: e.LastUsedAt, ProgressRows: e.ProgressRows,
		ConsecutiveFailures: e.ConsecutiveFailures, RefreshStartedAt: e.RefreshStartedAt, CancelRequested: e.CancelRequested, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
	if e.Serving != nil {
		out.Serving = &gen.ExtractServing{GenerationId: e.Serving.GenerationID, SizeBytes: e.Serving.SizeBytes, RowCount: e.Serving.RowCount, RefreshedAt: e.Serving.RefreshedAt}
	}
	return out
}

func ptrIfSet(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func fromAPIExtract(in gen.ExtractInput) extract.Input {
	out := extract.Input{
		Name: in.Name, SourceKind: string(in.SourceKind), SourceSchema: deref(in.SourceSchema), SourceTable: deref(in.SourceTable),
		ModelID: in.ModelId, Filter: deref(in.Filter), Cron: in.Cron, Timezone: in.Timezone,
		WindowStart: deref(in.WindowStart), WindowEnd: deref(in.WindowEnd),
		MaxStaleness: time.Duration(in.MaxStalenessSeconds) * time.Second, MaxRows: deref(in.MaxRows), MaxBytes: deref(in.MaxBytes),
		IdleDays: deref(in.IdleRetentionDays), Enabled: true, Version: deref(in.Version),
	}
	if in.DataSourceId != nil {
		out.DataSourceID = *in.DataSourceId
	}
	if in.Columns != nil {
		out.Columns = *in.Columns
	}
	if in.Enabled != nil {
		out.Enabled = *in.Enabled
	}
	out.Strategy = extract.StrategyFull
	if in.Strategy != nil {
		out.Strategy = string(*in.Strategy)
	}
	if c := in.StrategyConfig; c != nil {
		out.StrategyCfg = extract.StrategyConfig{
			WatermarkColumn: deref(c.WatermarkColumn), KeyColumns: deref(c.KeyColumns),
			LookbackSeconds: deref(c.LookbackSeconds), FullRefreshEverySeconds: deref(c.FullRefreshEverySeconds),
		}
	}
	return out
}

// GetExtractSettings implements gen.StrictServerInterface.
func (s *Server) GetExtractSettings(ctx context.Context, _ gen.GetExtractSettingsRequestObject) (gen.GetExtractSettingsResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	st, err := svc.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetExtractSettings200JSONResponse{Enabled: st.Enabled, Encryption: gen.ExtractSettingsEncryption(st.Encryption), QuotaBytes: st.QuotaBytes, UsedBytes: st.UsedBytes}, nil
}

// ListExtracts implements gen.StrictServerInterface.
func (s *Server) ListExtracts(ctx context.Context, req gen.ListExtractsRequestObject) (gen.ListExtractsResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	list, err := svc.List(ctx, req.Params.DataSourceId)
	if err != nil {
		return nil, extractError(err)
	}
	items := make([]gen.Extract, len(list))
	for i, e := range list {
		items[i] = toAPIExtract(e)
	}
	return gen.ListExtracts200JSONResponse{Items: items}, nil
}

// CreateExtract implements gen.StrictServerInterface.
func (s *Server) CreateExtract(ctx context.Context, req gen.CreateExtractRequestObject) (gen.CreateExtractResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	e, err := svc.Create(ctx, fromAPIExtract(*req.Body))
	if err != nil {
		return nil, extractError(err)
	}
	return gen.CreateExtract201JSONResponse(toAPIExtract(e)), nil
}

// GetExtract implements gen.StrictServerInterface.
func (s *Server) GetExtract(ctx context.Context, req gen.GetExtractRequestObject) (gen.GetExtractResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	e, err := svc.Get(ctx, req.ExtractId)
	if err != nil {
		return nil, extractError(err)
	}
	return gen.GetExtract200JSONResponse(toAPIExtract(e)), nil
}

// UpdateExtract implements gen.StrictServerInterface.
func (s *Server) UpdateExtract(ctx context.Context, req gen.UpdateExtractRequestObject) (gen.UpdateExtractResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	if req.Body.Version == nil {
		return nil, clientError(http.StatusUnprocessableEntity, "version is required when updating")
	}
	e, err := svc.Update(ctx, req.ExtractId, fromAPIExtract(*req.Body))
	if err != nil {
		return nil, extractError(err)
	}
	return gen.UpdateExtract200JSONResponse(toAPIExtract(e)), nil
}

// DeleteExtract implements gen.StrictServerInterface.
func (s *Server) DeleteExtract(ctx context.Context, req gen.DeleteExtractRequestObject) (gen.DeleteExtractResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	if err := svc.Delete(ctx, req.ExtractId); err != nil {
		return nil, extractError(err)
	}
	return gen.DeleteExtract204Response{}, nil
}

// RefreshExtract implements gen.StrictServerInterface.
func (s *Server) RefreshExtract(ctx context.Context, req gen.RefreshExtractRequestObject) (gen.RefreshExtractResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	e, err := svc.RequestRefresh(ctx, req.ExtractId)
	if err != nil {
		return nil, extractError(err)
	}
	return gen.RefreshExtract202JSONResponse(toAPIExtract(e)), nil
}

// CancelExtractRefresh implements gen.StrictServerInterface.
func (s *Server) CancelExtractRefresh(ctx context.Context, req gen.CancelExtractRefreshRequestObject) (gen.CancelExtractRefreshResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	e, err := svc.CancelRefresh(ctx, req.ExtractId)
	if err != nil {
		return nil, extractError(err)
	}
	return gen.CancelExtractRefresh202JSONResponse(toAPIExtract(e)), nil
}

// PauseExtract implements gen.StrictServerInterface.
func (s *Server) PauseExtract(ctx context.Context, req gen.PauseExtractRequestObject) (gen.PauseExtractResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	e, err := svc.SetEnabled(ctx, req.ExtractId, false)
	if err != nil {
		return nil, extractError(err)
	}
	return gen.PauseExtract200JSONResponse(toAPIExtract(e)), nil
}

// ResumeExtract implements gen.StrictServerInterface.
func (s *Server) ResumeExtract(ctx context.Context, req gen.ResumeExtractRequestObject) (gen.ResumeExtractResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	e, err := svc.SetEnabled(ctx, req.ExtractId, true)
	if err != nil {
		return nil, extractError(err)
	}
	return gen.ResumeExtract200JSONResponse(toAPIExtract(e)), nil
}

// ListExtractGenerations implements gen.StrictServerInterface.
func (s *Server) ListExtractGenerations(ctx context.Context, req gen.ListExtractGenerationsRequestObject) (gen.ListExtractGenerationsResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	gens, err := svc.Generations(ctx, req.ExtractId)
	if err != nil {
		return nil, extractError(err)
	}
	items := make([]gen.ExtractGeneration, len(gens))
	for i, g := range gens {
		items[i] = gen.ExtractGeneration{Id: g.ID, State: gen.ExtractGenerationState(g.State), SizeBytes: g.SizeBytes, RowCount: g.RowCount, CreatedAt: g.CreatedAt, PromotedAt: g.PromotedAt, RetiredAt: g.RetiredAt}
	}
	return gen.ListExtractGenerations200JSONResponse{Items: items}, nil
}

// GetExtractMode implements gen.StrictServerInterface.
func (s *Server) GetExtractMode(ctx context.Context, req gen.GetExtractModeRequestObject) (gen.GetExtractModeResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	m, err := svc.GetMode(ctx, req.ScopeKind, req.ScopeId)
	if err != nil {
		return nil, extractError(err)
	}
	return gen.GetExtractMode200JSONResponse{ScopeKind: gen.ExtractModeScopeKind(m.ScopeKind), ScopeId: m.ScopeID, Mode: gen.ExtractModeMode(m.Mode)}, nil
}

// SetExtractMode implements gen.StrictServerInterface.
func (s *Server) SetExtractMode(ctx context.Context, req gen.SetExtractModeRequestObject) (gen.SetExtractModeResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	m, err := svc.SetMode(ctx, req.ScopeKind, req.ScopeId, string(req.Body.Mode))
	if err != nil {
		return nil, extractError(err)
	}
	return gen.SetExtractMode200JSONResponse{ScopeKind: gen.ExtractModeScopeKind(m.ScopeKind), ScopeId: m.ScopeID, Mode: gen.ExtractModeMode(m.Mode)}, nil
}

// PurgeExtractData implements gen.StrictServerInterface.
func (s *Server) PurgeExtractData(ctx context.Context, req gen.PurgeExtractDataRequestObject) (gen.PurgeExtractDataResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	e, err := svc.PurgeData(ctx, req.ExtractId)
	if err != nil {
		return nil, extractError(err)
	}
	return gen.PurgeExtractData200JSONResponse(toAPIExtract(e)), nil
}

// EraseExtractData implements gen.StrictServerInterface.
func (s *Server) EraseExtractData(ctx context.Context, req gen.EraseExtractDataRequestObject) (gen.EraseExtractDataResponseObject, error) {
	svc, err := s.extracts()
	if err != nil {
		return nil, err
	}
	ids, err := svc.Erase(ctx, extract.EraseScope{
		DataSourceID: req.Body.DataSourceId, Schema: deref(req.Body.Schema), Table: deref(req.Body.Table),
	})
	if err != nil {
		return nil, extractError(err)
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return gen.EraseExtractData202JSONResponse(gen.ExtractEraseResult{ExtractIds: ids}), nil
}
