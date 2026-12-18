// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/licenseadmin"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
)

// GetLicenseSeats implements gen.StrictServerInterface.
func (s *Server) GetLicenseSeats(ctx context.Context, _ gen.GetLicenseSeatsRequestObject) (gen.GetLicenseSeatsResponseObject, error) {
	if s.deps.Seats == nil {
		return nil, errUnavailable
	}
	u, err := s.deps.Seats.Refresh(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetLicenseSeats200JSONResponse{
		Named: u.Named, Viewers: u.Viewers, NamedLimit: u.NamedLimit, ViewerLimit: u.ViewerLimit,
		WindowDays: int(u.Window / (24 * time.Hour)), Enforced: u.Enforced, AtLimit: u.AtLimit,
		OverLimit: u.OverLimit, Blocking: u.Blocking,
	}
	if !u.OverSince.IsZero() {
		out.OverSince, out.CourtesyEnds = &u.OverSince, &u.CourtesyEnds
	}
	return out, nil
}

// GetLicenseUsageReport implements gen.StrictServerInterface. The report is
// only returned to the administrator who asks; nothing is sent anywhere.
func (s *Server) GetLicenseUsageReport(ctx context.Context, _ gen.GetLicenseUsageReportRequestObject) (gen.GetLicenseUsageReportResponseObject, error) {
	if s.deps.Seats == nil {
		return nil, errUnavailable
	}
	r, err := s.deps.Seats.Report(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetLicenseUsageReport200JSONResponse{Payload: r.Payload, Alg: r.Algorithm, Signature: r.Signature}, nil
}

// licenseStatus converts a snapshot to the API shape; the key is never in it.
func licenseStatus(snap license.Snapshot) gen.LicenseStatus {
	out := gen.LicenseStatus{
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
	return out
}

// GetLicense implements gen.StrictServerInterface. It returns what the web
// app needs to show editions and locked features; the key is never included.
func (s *Server) GetLicense(context.Context, gen.GetLicenseRequestObject) (gen.GetLicenseResponseObject, error) {
	return gen.GetLicense200JSONResponse(licenseStatus(s.deps.License.Snapshot())), nil
}

func licenseAdmin(v licenseadmin.View) gen.LicenseAdmin {
	return gen.LicenseAdmin{
		License: licenseStatus(v.Snapshot), InstanceId: v.InstanceID,
		Source: gen.LicenseAdminSource(v.Source), CanReplace: v.CanReplace,
	}
}

// GetLicenseAdmin implements gen.StrictServerInterface.
func (s *Server) GetLicenseAdmin(ctx context.Context, _ gen.GetLicenseAdminRequestObject) (gen.GetLicenseAdminResponseObject, error) {
	if s.deps.LicenseAdmin == nil {
		return nil, errUnavailable
	}
	return gen.GetLicenseAdmin200JSONResponse(licenseAdmin(s.deps.LicenseAdmin.View(ctx))), nil
}

// PutLicenseKey implements gen.StrictServerInterface. The key is verified
// offline, stored encrypted and active at once; it is never logged or echoed.
func (s *Server) PutLicenseKey(ctx context.Context, req gen.PutLicenseKeyRequestObject) (gen.PutLicenseKeyResponseObject, error) {
	if s.deps.LicenseAdmin == nil {
		return nil, errUnavailable
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	v, err := s.deps.LicenseAdmin.Install(ctx, req.Body.Key)
	if err != nil {
		return nil, err
	}
	return gen.PutLicenseKey200JSONResponse(licenseAdmin(v)), nil
}

// DeleteLicenseKey implements gen.StrictServerInterface.
func (s *Server) DeleteLicenseKey(ctx context.Context, _ gen.DeleteLicenseKeyRequestObject) (gen.DeleteLicenseKeyResponseObject, error) {
	if s.deps.LicenseAdmin == nil {
		return nil, errUnavailable
	}
	v, err := s.deps.LicenseAdmin.Remove(ctx)
	if err != nil {
		return nil, err
	}
	return gen.DeleteLicenseKey200JSONResponse(licenseAdmin(v)), nil
}

// licenseProblem renders license.Require errors as problem+json: 403 with the
// stable code "feature_locked", the feature and the plan that includes it, so
// that clients show an upgrade hint instead of a generic error.
func licenseProblem(err error) (problem.Details, bool) {
	var ke *license.KeyError
	switch {
	case errors.As(err, &ke):
		d := problem.New(http.StatusUnprocessableEntity, "This license key cannot be used: "+keyReasonText(ke.Reason))
		d.Code = "invalid_license_key"
		d.Extensions = map[string]any{"reason": ke.Reason}
		return d, true
	case errors.Is(err, licenseadmin.ErrManagedByEnvironment):
		d := problem.New(http.StatusConflict, "The license key is set with KPIVIA_LICENSE_KEY or KPIVIA_LICENSE_FILE. Change it there and restart.")
		d.Code = "license_managed_by_environment"
		return d, true
	case errors.Is(err, licenseadmin.ErrNoEncryption):
		d := problem.New(http.StatusServiceUnavailable, "Uploading a license key needs the encryption keys (KPIVIA_ENCRYPTION_KEYS).")
		d.Code = "encryption_unavailable"
		return d, true
	case errors.Is(err, licenseadmin.ErrNoUploadedKey):
		d := problem.New(http.StatusNotFound, "No license key has been uploaded.")
		d.Code = "no_uploaded_key"
		return d, true
	}
	var le *license.LockedError
	if !errors.As(err, &le) {
		return problem.Details{}, false
	}
	d := problem.New(http.StatusForbidden, "This feature is not included in your edition. It needs the "+string(le.RequiredPlan)+" edition.")
	d.Code = "feature_locked"
	d.Extensions = map[string]any{"feature": string(le.Feature), "requiredPlan": string(le.RequiredPlan), "licenseStatus": string(le.Status)}
	return d, true
}

func keyReasonText(reason string) string {
	switch reason {
	case "unknown_key":
		return "it was signed with a key this version does not trust."
	case "bad_signature":
		return "the signature does not match; the key may be damaged or altered."
	case "invalid_claims":
		return "its contents are not valid."
	case "other_instance":
		return "it was issued for another installation."
	case "expired":
		return "it has expired and its grace period has ended."
	}
	return "it is not a license key. Paste the whole key."
}
