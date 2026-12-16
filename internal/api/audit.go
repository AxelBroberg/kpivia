// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/audit"
)

// ListAuditEvents implements gen.StrictServerInterface.
func (s *Server) ListAuditEvents(ctx context.Context, req gen.ListAuditEventsRequestObject) (gen.ListAuditEventsResponseObject, error) {
	if s.deps.AuditDB == nil {
		return nil, errUnavailable
	}
	p := req.Params
	f := audit.Filter{
		Action: deref(p.Action), ActorID: deref(p.ActorId), TargetType: deref(p.TargetType), TargetID: deref(p.TargetId),
	}
	if p.After != nil {
		f.AfterSeq = *p.After
	}
	if p.Limit != nil {
		f.Limit = *p.Limit
	}
	if p.Outcome != nil {
		f.Outcome = audit.Outcome(*p.Outcome)
	}
	if p.Since != nil {
		f.Since = *p.Since
	}
	if p.Until != nil {
		f.Until = *p.Until
	}
	events, err := audit.Search(ctx, s.deps.AuditDB, f)
	if err != nil {
		return nil, err
	}
	// Exported and gen.AuditEvent describe the same JSON document; convert
	// through it rather than mapping each nested field by hand.
	raw, err := json.Marshal(events)
	if err != nil {
		return nil, err
	}
	out := gen.ListAuditEvents200JSONResponse{}
	if err := json.Unmarshal(raw, &out.Events); err != nil {
		return nil, fmt.Errorf("convert audit events: %w", err)
	}
	if out.Events == nil {
		out.Events = []gen.AuditEvent{}
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if len(events) == min(limit, 500) {
		next := events[len(events)-1].Seq
		out.NextAfter = &next
	}
	return out, nil
}

// VerifyAuditLog implements gen.StrictServerInterface.
func (s *Server) VerifyAuditLog(ctx context.Context, _ gen.VerifyAuditLogRequestObject) (gen.VerifyAuditLogResponseObject, error) {
	if s.deps.AuditDB == nil {
		return nil, errUnavailable
	}
	rep, err := audit.Verify(ctx, s.deps.AuditDB)
	if err != nil {
		return nil, err
	}
	out := gen.VerifyAuditLog200JSONResponse{
		Ok: rep.OK(), Events: rep.Events, Pseudonymised: rep.Pseudonymised, HeadSeq: rep.HeadSeq,
		HeadHash: hex.EncodeToString(rep.HeadHash), ProblemCount: rep.ProblemCount,
	}
	out.Problems = make([]struct {
		Reason string `json:"reason"`
		Seq    int64  `json:"seq"`
	}, 0, len(rep.Problems))
	for _, p := range rep.Problems {
		out.Problems = append(out.Problems, struct {
			Reason string `json:"reason"`
			Seq    int64  `json:"seq"`
		}{p.Reason, p.Seq})
	}
	return out, nil
}
