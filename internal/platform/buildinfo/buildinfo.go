// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package buildinfo exposes version information about the running binary.
//
// Release builds set the variables with -ldflags, for example:
//
//	-X github.com/AxelBroberg/kpivia/internal/platform/buildinfo.version=1.2.3
//	-X github.com/AxelBroberg/kpivia/internal/platform/buildinfo.commit=abc1234
//	-X github.com/AxelBroberg/kpivia/internal/platform/buildinfo.buildTime=2026-12-15T12:00:00Z
//
// When they are not set, the VCS information embedded by the Go toolchain is
// used where available.
package buildinfo

import (
	"runtime"
	"runtime/debug"
	"sync"
)

// Set at link time; see the package documentation.
var (
	version   = "dev"
	commit    = ""
	buildTime = ""
)

// Info describes the running build.
type Info struct {
	Version   string
	Commit    string
	BuildTime string
	GoVersion string
}

// Get returns the build information of the running binary.
var Get = sync.OnceValue(func() Info {
	info := Info{
		Version:   version,
		Commit:    commit,
		BuildTime: buildTime,
		GoVersion: runtime.Version(),
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		var modified bool
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if info.Commit == "" {
					info.Commit = s.Value
				}
			case "vcs.time":
				if info.BuildTime == "" {
					info.BuildTime = s.Value
				}
			case "vcs.modified":
				modified = s.Value == "true"
			}
		}
		if modified && commit == "" && info.Commit != "" {
			info.Commit += "-dirty"
		}
	}
	if info.Commit == "" {
		info.Commit = "unknown"
	}
	if info.BuildTime == "" {
		info.BuildTime = "unknown"
	}
	return info
})
