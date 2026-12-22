// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"math"
	"net/http"
	"net/mail"
	"runtime"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia"
	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/buildinfo"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
	"github.com/AxelBroberg/kpivia/internal/platform/opsalert"
	"github.com/AxelBroberg/kpivia/internal/platform/setupstate"
)

// GetVersion returns build information about the running server.
func (s *Server) GetVersion(context.Context, gen.GetVersionRequestObject) (gen.GetVersionResponseObject, error) {
	bi := buildinfo.Get()
	return gen.GetVersion200JSONResponse{
		Version:   bi.Version,
		Commit:    bi.Commit,
		BuildTime: bi.BuildTime,
	}, nil
}

// GetUpdateStatus implements gen.StrictServerInterface.
func (s *Server) GetUpdateStatus(context.Context, gen.GetUpdateStatusRequestObject) (gen.GetUpdateStatusResponseObject, error) {
	if s.deps.Updates == nil {
		return gen.GetUpdateStatus200JSONResponse{CurrentVersion: buildinfo.Get().Version}, nil
	}
	st := s.deps.Updates.Status()
	out := gen.GetUpdateStatus200JSONResponse{
		Enabled: st.Enabled, CurrentVersion: st.Current, LatestVersion: st.Latest,
		UpdateAvailable: st.UpdateAvailable, Security: st.Security,
		ReleaseUrl: st.ReleaseURL, Notes: st.Notes, Error: st.Error,
	}
	if !st.PublishedAt.IsZero() {
		out.PublishedAt = &st.PublishedAt
	}
	if !st.CheckedAt.IsZero() {
		out.CheckedAt = &st.CheckedAt
	}
	return out, nil
}

// GetSystemStatus implements gen.StrictServerInterface.
func (s *Server) GetSystemStatus(ctx context.Context, _ gen.GetSystemStatusRequestObject) (gen.GetSystemStatusResponseObject, error) {
	return gen.GetSystemStatus200JSONResponse(s.systemStatus(ctx)), nil
}

func (s *Server) systemStatus(ctx context.Context) gen.SystemStatus {
	bi := buildinfo.Get()
	rep := s.deps.Readiness.Run(ctx)
	alerts := s.opsAlerts(ctx)
	checks := make([]gen.CheckResult, 0, len(rep.Checks))
	for _, c := range rep.Checks {
		checks = append(checks, gen.CheckResult{Name: c.Name, Status: gen.CheckStatus(c.Status)})
	}
	return gen.SystemStatus{
		Version:            gen.VersionInfo{Version: bi.Version, Commit: bi.Commit, BuildTime: bi.BuildTime},
		GoVersion:          bi.GoVersion,
		Roles:              s.deps.Roles,
		Database:           s.deps.AuditDB != nil,
		JobsRunning:        s.deps.Jobs != nil && s.deps.Jobs.Running(),
		MailConfigured:     s.deps.Mailer != nil,
		UpdateCheckEnabled: s.deps.UpdateCheck,
		Checks:             checks,
		Time:               time.Now().UTC(),
		Alerts:             alerts,
		Setup:              s.setupChecklist(ctx),
	}
}

// opsAlerts lists recent failed jobs and deliveries; a query error is logged
// and reads as no alerts so that the status page still loads.
func (s *Server) opsAlerts(ctx context.Context) []gen.OpsAlert {
	out := []gen.OpsAlert{}
	if s.deps.AuditDB == nil {
		return out
	}
	found, err := opsalert.Recent(ctx, s.deps.AuditDB, time.Now())
	if err != nil {
		logging.FromContext(ctx).Warn("reading operational alerts failed", "error", err)
		return out
	}
	for _, a := range found {
		o := gen.OpsAlert{Code: gen.OpsAlertCode(a.Code), Subject: a.Subject, Count: a.Count, Last: a.Last}
		if a.Target != "" {
			o.TargetId = &a.Target
		}
		if a.Name != "" {
			o.TargetName = &a.Name
		}
		out = append(out, o)
	}
	return out
}

// DismissProblem implements gen.StrictServerInterface.
func (s *Server) DismissProblem(ctx context.Context, req gen.DismissProblemRequestObject) (gen.DismissProblemResponseObject, error) {
	if s.deps.AuditDB == nil {
		return nil, clientError(http.StatusServiceUnavailable, "This server runs without a database.")
	}
	b := req.Body
	target := ""
	if b.TargetId != nil {
		target = *b.TargetId
	}
	n, err := opsalert.Dismiss(ctx, s.deps.AuditDB, time.Now(), string(b.Code), b.Subject, target, b.Before)
	if err != nil {
		return nil, err
	}
	if n > 0 && s.deps.Audit != nil {
		if err := s.deps.Audit.Record(ctx, audit.Event{
			Actor: actorOfCaller(ctx), Action: "status.problem.dismiss",
			Target:  audit.Target{Type: "problem", ID: string(b.Code)},
			Outcome: audit.Success,
			Details: map[string]any{"subject": b.Subject, "targetId": target, "failures": n},
		}); err != nil {
			logging.FromContext(ctx).Error("audit problem dismissal", "error", err)
		}
	}
	return gen.DismissProblem204Response{}, nil
}

var errNoMail = clientError(http.StatusServiceUnavailable, "Email is not configured: set KPIVIA_SMTP_HOST and KPIVIA_SMTP_FROM.")

// SendTestEmail implements gen.StrictServerInterface.
func (s *Server) SendTestEmail(ctx context.Context, req gen.SendTestEmailRequestObject) (gen.SendTestEmailResponseObject, error) {
	if s.deps.Mailer == nil {
		return nil, errNoMail
	}
	to := strings.TrimSpace(string(req.Body.To))
	addr, err := mail.ParseAddress(to)
	if err != nil || addr.Name != "" || addr.Address != to {
		return nil, clientError(http.StatusBadRequest, "Enter a plain email address.")
	}
	err = s.deps.Mailer.Send(ctx, kmail.Message{
		To: to, Subject: "Kpivia test email",
		Text: "This is a test message from your Kpivia server. If you can read it, outgoing email works.",
	})
	if err != nil {
		logging.FromContext(ctx).Warn("test email failed", "error", err)
		return nil, clientError(http.StatusBadGateway, "The SMTP server did not accept the message. Check the server log.")
	}
	return gen.SendTestEmail204Response{}, nil
}

// GetDiagnostics implements gen.StrictServerInterface.
func (s *Server) GetDiagnostics(ctx context.Context, _ gen.GetDiagnosticsRequestObject) (gen.GetDiagnosticsResponseObject, error) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	heap := int64(math.MaxInt64)
	if ms.HeapAlloc <= math.MaxInt64 {
		heap = int64(ms.HeapAlloc)
	}
	settings := s.deps.Settings
	if settings == nil {
		settings = map[string]string{}
	}
	// The bundle is sent to support, so it names no items.
	status := s.systemStatus(ctx)
	for i := range status.Alerts {
		status.Alerts[i].TargetId, status.Alerts[i].TargetName = nil, nil
	}
	return gen.GetDiagnostics200JSONResponse{
		GeneratedAt: time.Now().UTC(),
		Status:      status,
		Os:          runtime.GOOS, Arch: runtime.GOARCH, Cpus: runtime.NumCPU(),
		Goroutines: runtime.NumGoroutine(), HeapBytes: heap,
		Settings: settings,
	}, nil
}

// GetThirdPartyNotices implements gen.StrictServerInterface.
func (s *Server) GetThirdPartyNotices(context.Context, gen.GetThirdPartyNoticesRequestObject) (gen.GetThirdPartyNoticesResponseObject, error) {
	return gen.GetThirdPartyNotices200TextResponse(kpivia.ThirdPartyNotices), nil
}

// setupChecklist reports the first-run steps; a query error is logged and
// reads as "not done" so that the status page still loads.
func (s *Server) setupChecklist(ctx context.Context) gen.SetupChecklist {
	c := gen.SetupChecklist{PublicUrl: s.deps.PublicURLSet, Mail: s.deps.Mailer != nil}
	if s.deps.AuditDB == nil {
		return c
	}
	st, err := setupstate.Load(ctx, s.deps.AuditDB)
	if err != nil {
		logging.FromContext(ctx).Warn("reading setup state failed", "error", err)
		return c
	}
	c.DataSource, c.Dashboard = st.DataSource, st.Dashboard
	return c
}
