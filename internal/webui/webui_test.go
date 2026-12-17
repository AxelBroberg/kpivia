// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":             {Data: []byte("<!doctype html><title>app</title>")},
		"favicon.svg":            {Data: []byte("<svg/>")},
		"manifest.webmanifest":   {Data: []byte("{}")},
		"sw.js":                  {Data: []byte("self.skipWaiting()")},
		"assets/index-abc12.js":  {Data: []byte("console.log(1)")},
		"assets/index-abc12.css": {Data: []byte("body{}")},
	}
}

func TestHandler(t *testing.T) {
	h, err := Handler(testFS())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, method, path string
		status             int
		body, cache, ctype string
	}{
		{"root", http.MethodGet, "/", 200, "<title>app</title>", "no-cache", "text/html"},
		{"index.html served", http.MethodGet, "/index.html", 200, "<title>app</title>", "no-cache", "text/html"},
		{"client route falls back", http.MethodGet, "/dashboards/42", 200, "<title>app</title>", "no-cache", "text/html"},
		{"assets dir falls back", http.MethodGet, "/assets", 200, "<title>app</title>", "no-cache", "text/html"},
		{"hashed asset immutable", http.MethodGet, "/assets/index-abc12.js", 200, "console.log", "public, max-age=31536000, immutable", "text/javascript"},
		{"hashed css", http.MethodGet, "/assets/index-abc12.css", 200, "body{}", "public, max-age=31536000, immutable", "text/css"},
		{"root file revalidated", http.MethodGet, "/favicon.svg", 200, "<svg/>", "no-cache", "image/svg+xml"},
		{"web app manifest", http.MethodGet, "/manifest.webmanifest", 200, "{}", "no-cache", "application/manifest+json"},
		{"service worker always revalidated", http.MethodGet, "/sw.js", 200, "self.skipWaiting", "no-cache", "text/javascript"},
		{"missing asset is 404", http.MethodGet, "/assets/index-old99.js", 404, "", "", ""},
		{"missing file with ext is 404", http.MethodGet, "/favicon.ico", 404, "", "", ""},
		{"traversal is contained", http.MethodGet, "/../../etc/passwd", 200, "<title>app</title>", "no-cache", "text/html"},
		{"head allowed", http.MethodHead, "/", 200, "", "no-cache", "text/html"},
		{"post rejected", http.MethodPost, "/", 405, "", "", "application/problem+json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, "/", nil)
			req.URL.Path = tt.path
			h.ServeHTTP(rec, req)

			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tt.status, rec.Body.String())
			}
			if tt.body != "" && !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("body %q lacks %q", rec.Body.String(), tt.body)
			}
			if tt.cache != "" && rec.Header().Get("Cache-Control") != tt.cache {
				t.Errorf("Cache-Control = %q, want %q", rec.Header().Get("Cache-Control"), tt.cache)
			}
			if tt.ctype != "" && !strings.HasPrefix(rec.Header().Get("Content-Type"), tt.ctype) {
				t.Errorf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), tt.ctype)
			}
		})
	}
}

func TestHandlerRequiresIndex(t *testing.T) {
	if _, err := Handler(fstest.MapFS{}); err == nil {
		t.Fatal("want error without index.html")
	}
}

func TestAssetsPlaceholder(t *testing.T) {
	// Tests build without the embedui tag, so the placeholder is served.
	b, err := fs.ReadFile(Assets(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "not embedded") {
		t.Errorf("unexpected placeholder: %s", b)
	}
}
