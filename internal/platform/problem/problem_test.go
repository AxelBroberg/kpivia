// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package problem

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
)

func TestWrite(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req = req.WithContext(requestid.NewContext(req.Context(), "rid-1"))
	rec := httptest.NewRecorder()

	Error(rec, req, http.StatusConflict, "already exists")

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != ContentType || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("headers = %v", rec.Header())
	}
	var got Details
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := Details{Type: DefaultType, Title: "Conflict", Status: 409, Detail: "already exists", RequestID: "rid-1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestWriteAddsTraceID(t *testing.T) {
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{0xab},
		SpanID:  trace.SpanID{0x01},
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req = req.WithContext(trace.ContextWithSpanContext(requestid.NewContext(req.Context(), "rid-1"), sc))
	rec := httptest.NewRecorder()

	Error(rec, req, http.StatusNotFound, "")

	var got Details
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.TraceID != sc.TraceID().String() || got.RequestID != "rid-1" {
		t.Errorf("got %+v", got)
	}
}

func TestExtensions(t *testing.T) {
	d := New(422, "too short")
	d.Code = "password_too_short"
	d.Extensions = map[string]any{"minLength": 12, "status": 999}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if m["minLength"] != float64(12) || m["status"] != float64(422) || m["code"] != "password_too_short" {
		t.Fatalf("got %s", b)
	}
}
