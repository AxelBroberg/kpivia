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
