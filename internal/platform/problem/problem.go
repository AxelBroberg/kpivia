// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package problem writes RFC 9457 problem details (application/problem+json).
//
// Every error response produced by the Kpivia HTTP API uses this format, which
// is described by the Problem schema in api/openapi.yaml.
package problem

import (
	"encoding/json"
	"net/http"

	"go.opentelemetry.io/otel/trace"

	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
)

// ContentType is the media type of an RFC 9457 problem details document.
const ContentType = "application/problem+json"

// DefaultType is the problem type used when no more specific type applies.
const DefaultType = "about:blank"

// Details is an RFC 9457 problem details object.
type Details struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail,omitempty"`
	Instance  string `json:"instance,omitempty"`
	RequestID string `json:"requestId,omitempty"`
	// TraceID is the OpenTelemetry trace ID of the request, if it is traced.
	TraceID string `json:"traceId,omitempty"`
	// Code is a stable, machine-readable error code (for example
	// "password_too_short") that clients use to pick a translated message.
	Code string `json:"code,omitempty"`
	// Extensions are additional members (RFC 9457 section 3.2), for example
	// {"minLength": 12}. They must not shadow the standard members.
	Extensions map[string]any `json:"-"`
}

// MarshalJSON encodes the standard members and Extensions as one object.
func (d Details) MarshalJSON() ([]byte, error) {
	type plain Details
	b, err := json.Marshal(plain(d))
	if err != nil || len(d.Extensions) == 0 {
		return b, err
	}
	m := map[string]any{}
	for k, v := range d.Extensions {
		m[k] = v
	}
	var std map[string]any
	if err := json.Unmarshal(b, &std); err != nil {
		return nil, err
	}
	for k, v := range std {
		m[k] = v // standard members win
	}
	return json.Marshal(m)
}

// New returns problem details for the given HTTP status with the standard
// status text as title and the "about:blank" type.
func New(status int, detail string) Details {
	return Details{
		Type:   DefaultType,
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
	}
}

// Write writes p as the response. If p.RequestID or p.TraceID is empty, the
// request ID of r (set by the request ID middleware) and the trace ID of its
// active span are added. Write never adds internal
// error details: callers must put only client-safe text in Detail.
func Write(w http.ResponseWriter, r *http.Request, p Details) {
	if p.Type == "" {
		p.Type = DefaultType
	}
	if p.Title == "" {
		p.Title = http.StatusText(p.Status)
	}
	if p.RequestID == "" && r != nil {
		p.RequestID = requestid.FromContext(r.Context())
	}
	if p.TraceID == "" && r != nil {
		if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
			p.TraceID = sc.TraceID().String()
		}
	}
	h := w.Header()
	h.Set("Content-Type", ContentType)
	h.Set("Cache-Control", "no-store")
	h.Del("Content-Length")
	w.WriteHeader(p.Status)
	// The status line is already sent, so an encoding error cannot be
	// reported to the client; Details always encodes.
	_ = json.NewEncoder(w).Encode(p)
}

// Error writes a problem with the standard title for status and the given
// client-safe detail.
func Error(w http.ResponseWriter, r *http.Request, status int, detail string) {
	Write(w, r, New(status, detail))
}
