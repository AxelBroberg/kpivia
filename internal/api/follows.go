// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/insight"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// DigestRunner builds metric digests for the scheduler. Like SemanticRunner
// it takes the semantic query path as the subject in ctx, so a digest holds
// only what that subject's row and column policies and data source grants
// allow.
type DigestRunner struct{ s *Server }

// NewDigestRunner builds a DigestRunner from the same dependencies as the
// API server.
func NewDigestRunner(d Deps) DigestRunner { return DigestRunner{s: NewServer(d)} }

type followFilter struct {
	Field  string               `json:"field"`
	Op     gen.SemanticFilterOp `json:"op"`
	Values *[]gen.SemanticValue `json:"values,omitempty"`
}

func decodeFilters(raw json.RawMessage) ([]*semantic.QueryFilter, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var in []followFilter
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("%w: filters: %w", schedule.ErrInvalid, err)
	}
	out := make([]*semantic.QueryFilter, 0, len(in))
	for _, f := range in {
		vs, err := values(f.Values)
		if err != nil {
			return nil, fmt.Errorf("%w: filter values: %w", schedule.ErrInvalid, err)
		}
		out = append(out, &semantic.QueryFilter{Field: f.Field, Op: semantic.FilterOp(f.Op), Values: vs})
	}
	return out, nil
}

// Validate implements schedule.DigestBuilder.
func (r DigestRunner) Validate(ctx context.Context, spec schedule.FollowSpec) error {
	st, err := r.s.semanticStore()
	if err != nil {
		return err
	}
	p, err := st.Project(ctx)
	if err != nil {
		return err
	}
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", schedule.ErrInvalid, fmt.Sprintf(format, args...))
	}
	mod, name, ok := strings.Cut(spec.Measure, ".")
	m := p.Model(mod)
	if !ok || m == nil || (m.Measure(name) == nil && m.Metric(name) == nil) {
		return bad("%q is not a measure or metric of the semantic layer", spec.Measure)
	}
	tmod, tname, ok := strings.Cut(spec.TimeDimension, ".")
	var td *semantic.Dimension
	if tm := p.Model(tmod); ok && tm != nil {
		td = tm.Dimension(tname)
	}
	if td == nil || (td.Type != semantic.TypeDate && td.Type != semantic.TypeTimestamp) {
		return bad("%q is not a date or timestamp dimension", spec.TimeDimension)
	}
	if _, err := decodeFilters(spec.Filters); err != nil {
		return err
	}
	// The creator must be able to see the data themselves.
	src, err := r.s.dataSourceByName(ctx, m.DataSource)
	if err != nil {
		return err
	}
	return r.s.requireDataSource(ctx, authz.LevelView, src.ID)
}

// Build implements schedule.DigestBuilder.
func (r DigestRunner) Build(ctx context.Context, spec schedule.FollowSpec, f insight.Frequency, loc *time.Location, now time.Time) (*insight.Digest, error) {
	st, err := r.s.semanticStore()
	if err != nil {
		return nil, err
	}
	p, err := st.Project(ctx)
	if err != nil {
		return nil, err
	}
	filters, err := decodeFilters(spec.Filters)
	if err != nil {
		return nil, err
	}
	return insight.BuildDigest(ctx, p, insightExecutor(r), insight.DigestRequest{
		Measure: spec.Measure, TimeDimension: spec.TimeDimension, Filters: filters, Segments: spec.Segments,
		Frequency: f, Location: loc, Now: now, Dimensions: spec.Dimensions,
	})
}

func toAPIFollow(f schedule.Follow) gen.Follow {
	rs := make([]gen.FollowRecipient, len(f.Recipients))
	for i, r := range f.Recipients {
		id, label := r.ID, r.Label
		rs[i] = gen.FollowRecipient{Id: &id, Kind: gen.FollowRecipientKind(r.Kind), UserId: r.UserID, ChannelId: r.ChannelID, Label: &label, Unsubscribed: r.Unsubscribed}
		if r.Email != "" {
			e := gen.Email(r.Email)
			rs[i].Email = &e
		}
		if r.Frequency != "" {
			fr := gen.DigestFrequency(r.Frequency)
			rs[i].Frequency = &fr
		}
	}
	out := gen.Follow{
		Id: f.ID, OwnerId: f.OwnerID, Name: f.Name, Measure: f.Measure, TimeDimension: f.TimeDimension,
		Segments: f.Segments, Dimensions: f.Dimensions, Frequency: gen.DigestFrequency(f.Frequency), Hour: f.Hour,
		Timezone: f.Timezone, SendAsOwner: f.SendAsOwner, Enabled: f.Enabled, NextRunAt: f.NextRunAt, LastRunAt: f.LastRunAt,
		Recipients: rs, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
	}
	_ = json.Unmarshal(f.Filters, &out.Filters)
	if out.Filters == nil {
		out.Filters = []struct {
			Field  string               `json:"field"`
			Op     gen.SemanticFilterOp `json:"op"`
			Values *[]gen.SemanticValue `json:"values,omitempty"`
		}{}
	}
	return out
}

func fromAPIFollow(in gen.FollowInput) (schedule.FollowInput, error) {
	filters := json.RawMessage("[]")
	if in.Filters != nil {
		b, err := json.Marshal(*in.Filters)
		if err != nil {
			return schedule.FollowInput{}, clientError(http.StatusBadRequest, "The filters are not valid.")
		}
		filters = b
	}
	var rs []schedule.RecipientInput
	for _, r := range list(in.Recipients) {
		ri := schedule.RecipientInput{Kind: schedule.RecipientKind(r.Kind), UserID: r.UserId, ChannelID: r.ChannelId}
		if r.Email != nil {
			ri.Email = string(*r.Email)
		}
		rs = append(rs, ri)
	}
	hour := 7
	if in.Hour != nil {
		hour = *in.Hour
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return schedule.FollowInput{
		Name: in.Name,
		FollowSpec: schedule.FollowSpec{
			Measure: in.Measure, TimeDimension: in.TimeDimension, Filters: filters,
			Segments: list(in.Segments), Dimensions: list(in.Dimensions),
		},
		Frequency: insight.Frequency(in.Frequency), Hour: hour, Timezone: in.Timezone,
		SendAsOwner: deref(in.SendAsOwner), Enabled: enabled, Recipients: rs,
	}, nil
}

// ListFollows implements gen.StrictServerInterface.
func (s *Server) ListFollows(ctx context.Context, req gen.ListFollowsRequestObject) (gen.ListFollowsResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	fs, err := svc.ListFollows(ctx, deref(req.Params.All))
	if err != nil {
		return nil, scheduleError(err)
	}
	items := make([]gen.Follow, len(fs))
	for i, f := range fs {
		items[i] = toAPIFollow(f)
	}
	return gen.ListFollows200JSONResponse{Items: items}, nil
}

// CreateFollow implements gen.StrictServerInterface.
func (s *Server) CreateFollow(ctx context.Context, req gen.CreateFollowRequestObject) (gen.CreateFollowResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	in, err := fromAPIFollow(*req.Body)
	if err != nil {
		return nil, err
	}
	f, err := svc.CreateFollow(ctx, in)
	if err != nil {
		return nil, followError(err)
	}
	return gen.CreateFollow201JSONResponse(toAPIFollow(f)), nil
}

// GetFollow implements gen.StrictServerInterface.
func (s *Server) GetFollow(ctx context.Context, req gen.GetFollowRequestObject) (gen.GetFollowResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	f, err := svc.GetFollow(ctx, req.FollowId)
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.GetFollow200JSONResponse(toAPIFollow(f)), nil
}

// UpdateFollow implements gen.StrictServerInterface.
func (s *Server) UpdateFollow(ctx context.Context, req gen.UpdateFollowRequestObject) (gen.UpdateFollowResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	in, err := fromAPIFollow(*req.Body)
	if err != nil {
		return nil, err
	}
	f, err := svc.UpdateFollow(ctx, req.FollowId, in)
	if err != nil {
		return nil, followError(err)
	}
	return gen.UpdateFollow200JSONResponse(toAPIFollow(f)), nil
}

// DeleteFollow implements gen.StrictServerInterface.
func (s *Server) DeleteFollow(ctx context.Context, req gen.DeleteFollowRequestObject) (gen.DeleteFollowResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteFollow(ctx, req.FollowId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.DeleteFollow204Response{}, nil
}

// SendFollowNow implements gen.StrictServerInterface.
func (s *Server) SendFollowNow(ctx context.Context, req gen.SendFollowNowRequestObject) (gen.SendFollowNowResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.SendFollowNow(ctx, req.FollowId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.SendFollowNow202Response{}, nil
}

// followError adds the semantic layer's own errors (a policy that forbids
// the data, unknown fields) to the scheduler's.
func followError(err error) error {
	if p, ok := semanticProblem(err); ok && !errors.Is(err, schedule.ErrInvalid) {
		return clientError(p.Status, p.Detail)
	}
	return scheduleError(err)
}

func toAPIPreferences(p schedule.Preferences) gen.DigestPreferences {
	allowed := make([]gen.DigestFrequency, len(p.Allowed))
	for i, f := range p.Allowed {
		allowed[i] = gen.DigestFrequency(f)
	}
	return gen.DigestPreferences{
		Name: p.Name, Measure: p.Measure, Frequency: gen.DigestFrequency(p.Frequency),
		DefaultFrequency: gen.DigestFrequency(p.Default), Unsubscribed: p.Unsubscribed, AllowedFrequencies: allowed,
	}
}

// preferenceError never says whether a token exists: every failure of
// authentication is the same 404.
func preferenceError(err error) error {
	if errors.Is(err, schedule.ErrBadToken) {
		return clientError(http.StatusNotFound, "This link is not valid any more.")
	}
	return scheduleError(err)
}

// GetDigestPreferences implements gen.StrictServerInterface.
func (s *Server) GetDigestPreferences(ctx context.Context, req gen.GetDigestPreferencesRequestObject) (gen.GetDigestPreferencesResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	p, err := svc.GetPreferences(ctx, req.Body.Token)
	if err != nil {
		return nil, preferenceError(err)
	}
	return gen.GetDigestPreferences200JSONResponse(toAPIPreferences(p)), nil
}

// SetDigestPreferences implements gen.StrictServerInterface.
func (s *Server) SetDigestPreferences(ctx context.Context, req gen.SetDigestPreferencesRequestObject) (gen.SetDigestPreferencesResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	var c schedule.PreferenceChange
	switch req.Body.Action {
	case "unsubscribe":
		c.Unsubscribe = true
	case "resubscribe":
		c.Resubscribe = true
	case "frequency":
		if req.Body.Frequency == nil {
			return nil, clientError(http.StatusUnprocessableEntity, "Choose a frequency.")
		}
		c.Frequency = insight.Frequency(*req.Body.Frequency)
	}
	p, err := svc.SetPreferences(ctx, req.Body.Token, c)
	if err != nil {
		return nil, preferenceError(err)
	}
	return gen.SetDigestPreferences200JSONResponse(toAPIPreferences(p)), nil
}
