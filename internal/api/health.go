// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
)

// GetHealthz implements the liveness probe.
func (s *Server) GetHealthz(context.Context, gen.GetHealthzRequestObject) (gen.GetHealthzResponseObject, error) {
	return gen.GetHealthz200JSONResponse{Status: gen.LivenessStatusOk}, nil
}

// GetReadyz runs the registered readiness checks.
func (s *Server) GetReadyz(ctx context.Context, _ gen.GetReadyzRequestObject) (gen.GetReadyzResponseObject, error) {
	rep := s.deps.Readiness.Run(ctx)
	body := gen.Readiness{
		Status: gen.CheckStatus(rep.Status),
		Checks: make([]gen.CheckResult, 0, len(rep.Checks)),
	}
	for _, c := range rep.Checks {
		body.Checks = append(body.Checks, gen.CheckResult{Name: c.Name, Status: gen.CheckStatus(c.Status)})
	}
	if rep.Status != health.StatusOK {
		return gen.GetReadyz503JSONResponse(body), nil
	}
	return gen.GetReadyz200JSONResponse(body), nil
}
