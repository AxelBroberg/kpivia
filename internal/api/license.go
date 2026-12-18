// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
)

// GetLicense implements gen.StrictServerInterface. It returns what the web
// app needs to show editions and locked features; the key is never included.
func (s *Server) GetLicense(context.Context, gen.GetLicenseRequestObject) (gen.GetLicenseResponseObject, error) {
	snap := s.deps.License.Snapshot()
	out := gen.GetLicense200JSONResponse{
		Status:      gen.LicenseStatusStatus(snap.Status),
		Plan:        gen.LicenseStatusPlan(snap.Plan),
		Reason:      snap.Reason,
		LicenseId:   snap.LicenseID,
		Company:     snap.Company,
		Seats:       snap.Seats,
		ViewerSeats: snap.ViewerSeats,
		Features:    make([]string, 0, len(snap.Features)),
	}
	for _, f := range snap.Features {
		out.Features = append(out.Features, string(f))
	}
	if !snap.NotBefore.IsZero() {
		out.NotBefore = &snap.NotBefore
		out.Expires = &snap.Expires
		out.GraceEnds = &snap.GraceEnds
	}
	return out, nil
}

// licenseProblem renders license.Require errors as problem+json: 403 with the
// stable code "feature_locked", the feature and the plan that includes it, so
// that clients show an upgrade hint instead of a generic error.
func licenseProblem(err error) (problem.Details, bool) {
	var le *license.LockedError
	if !errors.As(err, &le) {
		return problem.Details{}, false
	}
	d := problem.New(http.StatusForbidden, "This feature is not included in your edition. It needs the "+string(le.RequiredPlan)+" edition.")
	d.Code = "feature_locked"
	d.Extensions = map[string]any{"feature": string(le.Feature), "requiredPlan": string(le.RequiredPlan), "licenseStatus": string(le.Status)}
	return d, true
}
