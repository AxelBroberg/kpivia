// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package webui serves the React single-page application.
//
// Files that exist in the asset tree are served directly. Vite emits
// content-hashed files under /assets/, which are cached for a year as
// immutable. Any other GET for a path without a file extension is answered
// with index.html so that client-side routes (TanStack Router) work on
// reload and deep links; index.html itself is never cached.
package webui

import (
	"bytes"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/web"
)

//go:embed placeholder
var placeholder embed.FS

// Assets returns the SPA built into the binary (see package web), or a
// placeholder page when the binary was built without the UI.
func Assets() fs.FS {
	if dist := web.Dist(); dist != nil {
		if _, err := fs.Stat(dist, "index.html"); err == nil {
			return dist
		}
	}
	sub, err := fs.Sub(placeholder, "placeholder")
	if err != nil {
		panic(err) // "placeholder" is a valid, embedded path
	}
	return sub
}

const (
	cacheImmutable = "public, max-age=31536000, immutable"
	cacheRevalid   = "no-cache"
	hashedPrefix   = "assets/"
)

// Handler serves the SPA from fsys, which must contain index.html.
func Handler(fsys fs.FS) (http.Handler, error) {
	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		return nil, errors.New("webui: asset tree has no index.html")
	}
	return &handler{fsys: fsys, index: index, modTime: time.Now()}, nil
}

type handler struct {
	fsys    fs.FS
	index   []byte
	modTime time.Time
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		problem.Error(w, r, http.StatusMethodNotAllowed, "")
		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || name == "index.html" {
		h.serveIndex(w, r)
		return
	}

	if f, err := h.fsys.Open(name); err == nil {
		st, statErr := f.Stat()
		_ = f.Close()
		if statErr == nil && !st.IsDir() {
			if strings.HasPrefix(name, hashedPrefix) {
				w.Header().Set("Cache-Control", cacheImmutable)
			} else {
				w.Header().Set("Cache-Control", cacheRevalid)
			}
			if path.Ext(name) == ".webmanifest" {
				// Not in Go's built-in MIME table; nosniff needs the right type.
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			// name is cleaned and rooted above, and fs.FS rejects ".." elements.
			http.ServeFileFS(w, r, h.fsys, name) //nolint:gosec // G703: see above
			return
		}
	}

	// A missing file with an extension (a stale hashed asset, favicon.ico,
	// ...) is a real 404: answering it with HTML would hide the error and
	// trip nosniff.
	if path.Ext(name) != "" {
		http.NotFound(w, r)
		return
	}
	h.serveIndex(w, r)
}

func (h *handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", cacheRevalid)
	http.ServeContent(w, r, "index.html", h.modTime, bytes.NewReader(h.index))
}
