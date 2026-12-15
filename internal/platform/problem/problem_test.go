package problem

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if got != want {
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
