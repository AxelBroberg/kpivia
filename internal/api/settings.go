package api

import (
	"context"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
)

// Setting is one effective, non-secret instance setting shown by
// ListSettings. Section is one of gen.SettingSection.
type Setting struct {
	Section string
	// Key is the environment variable that controls the setting.
	Key   string
	Value string
}

// ListSettings implements gen.StrictServerInterface. The values are built at
// startup by the application from its configuration and contain no secrets.
func (s *Server) ListSettings(context.Context, gen.ListSettingsRequestObject) (gen.ListSettingsResponseObject, error) {
	out := gen.ListSettings200JSONResponse{Items: make([]gen.Setting, 0, len(s.deps.Settings))}
	for _, v := range s.deps.Settings {
		out.Items = append(out.Items, gen.Setting{Section: gen.SettingSection(v.Section), Key: v.Key, Value: v.Value})
	}
	return out, nil
}
