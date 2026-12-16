package api

import (
	"context"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/platform/buildinfo"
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
