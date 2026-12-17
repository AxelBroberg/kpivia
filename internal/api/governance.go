// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	"bytes"
	"context"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
)

// GetUsageReport implements gen.StrictServerInterface.
func (s *Server) GetUsageReport(ctx context.Context, req gen.GetUsageReportRequestObject) (gen.GetUsageReportResponseObject, error) {
	if s.deps.Governance == nil {
		return nil, errUnavailable
	}
	u, err := s.deps.Governance.Usage(ctx, deref(req.Params.Days), deref(req.Params.StaleDays))
	if err != nil {
		return nil, err
	}
	out := gen.UsageReport{
		Since: u.Since, Until: u.Until, Days: u.Days, StaleDays: u.StaleDays,
		TotalQueries: u.TotalQueries, TotalFailures: u.TotalFailures, DistinctQueriers: u.DistinctQueriers,
		StaleItemsTotal: u.StaleItemsTotal,
		Daily:           []gen.UsageDay{}, TopQueriers: []gen.UsageQuerier{}, Content: []gen.UsageContentKind{}, StaleItems: []gen.UsageStaleItem{},
	}
	out.Users.Total, out.Users.Active, out.Users.Disabled, out.Users.Invited = u.Users.Total, u.Users.Active, u.Users.Disabled, u.Users.Invited
	out.Users.ServiceAccounts, out.Users.ActiveInPeriod, out.Users.NeverSignedIn = u.Users.ServiceAccounts, u.Users.ActiveInPeriod, u.Users.NeverSignedIn
	for _, d := range u.Daily {
		out.Daily = append(out.Daily, gen.UsageDay{Day: openapi_types.Date{Time: d.Day}, Queries: d.Queries, Failures: d.Failures})
	}
	for _, q := range u.TopQueriers {
		out.TopQueriers = append(out.TopQueriers, gen.UsageQuerier{Principal: q.Principal, DisplayName: q.DisplayName, Queries: q.Queries})
	}
	for _, k := range u.Content {
		out.Content = append(out.Content, gen.UsageContentKind{Kind: k.Kind, Count: k.Count, Stale: k.Stale})
	}
	for _, it := range u.StaleItems {
		out.StaleItems = append(out.StaleItems, gen.UsageStaleItem{Id: it.ID, Kind: it.Kind, Name: it.Name, UpdatedAt: it.UpdatedAt, UpdatedBy: it.UpdatedBy})
	}
	return gen.GetUsageReport200JSONResponse(out), nil
}

// GetAccessReview implements gen.StrictServerInterface.
func (s *Server) GetAccessReview(ctx context.Context, req gen.GetAccessReviewRequestObject) (gen.GetAccessReviewResponseObject, error) {
	if s.deps.Governance == nil {
		return nil, errUnavailable
	}
	rep, err := s.deps.Governance.AccessReview(ctx, deref(req.Params.InactiveDays))
	if err != nil {
		return nil, err
	}
	out := gen.AccessReview{GeneratedAt: rep.GeneratedAt, InactiveDays: rep.InactiveDays, Flagged: rep.Flagged, Entries: []gen.AccessReviewEntry{}}
	for _, e := range rep.Entries {
		flags := make([]gen.AccessReviewEntryFlags, 0, len(e.Flags))
		for _, f := range e.Flags {
			flags = append(flags, gen.AccessReviewEntryFlags(f))
		}
		out.Entries = append(out.Entries, gen.AccessReviewEntry{
			UserId: e.UserID, Email: e.Email, DisplayName: e.DisplayName,
			Kind: gen.AccessReviewEntryKind(e.Kind), Status: gen.AccessReviewEntryStatus(e.Status),
			LastLoginAt: e.LastLoginAt, Mfa: e.MFA, Roles: nonNil(e.Roles), Groups: nonNil(e.Groups),
			GroupRoles: nonNil(e.GroupRoles), ResourceGrants: e.ResourceGrants, Flags: flags,
		})
	}
	return gen.GetAccessReview200JSONResponse(out), nil
}

// ExportAccessReview implements gen.StrictServerInterface.
func (s *Server) ExportAccessReview(ctx context.Context, req gen.ExportAccessReviewRequestObject) (gen.ExportAccessReviewResponseObject, error) {
	if s.deps.Governance == nil {
		return nil, errUnavailable
	}
	rep, err := s.deps.Governance.AccessReview(ctx, deref(req.Params.InactiveDays))
	if err != nil {
		return nil, err
	}
	data, err := rep.CSV()
	if err != nil {
		return nil, err
	}
	// Audit before handing out the file: no record, no download.
	if err := s.deps.Governance.RecordExport(ctx, len(rep.Entries)); err != nil {
		return nil, err
	}
	return gen.ExportAccessReview200TextcsvResponse{Body: bytes.NewReader(data), ContentLength: int64(len(data))}, nil
}
