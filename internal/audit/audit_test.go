// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	"github.com/AxelBroberg/kpivia/internal/platform/requestid"
)

func validEvent() Event {
	return Event{
		Actor:   Actor{Type: ActorUser, ID: "0193e0b2-0000-7000-8000-000000000001", Name: "ada@example.com"},
		Action:  "auth.login",
		Target:  Target{Type: "user", ID: "0193e0b2-0000-7000-8000-000000000001"},
		Outcome: Success,
		Details: map[string]any{"method": "password", "mfa": true},
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*Event)
		ok     bool
	}{
		{"valid", func(*Event) {}, true},
		{"system actor without ID", func(e *Event) { e.Actor = Actor{Type: ActorSystem} }, true},
		{"anonymous actor", func(e *Event) { e.Actor = Actor{Type: ActorAnonymous}; e.Outcome = Failure }, true},
		{"no target", func(e *Event) { e.Target = Target{} }, true},
		{"nil details", func(e *Event) { e.Details = nil }, true},
		{"empty action", func(e *Event) { e.Action = "" }, false},
		{"single word action", func(e *Event) { e.Action = "login" }, false},
		{"uppercase action", func(e *Event) { e.Action = "Auth.Login" }, false},
		{"action with space", func(e *Event) { e.Action = "auth.log in" }, false},
		{"unknown actor type", func(e *Event) { e.Actor.Type = "robot" }, false},
		{"user without ID", func(e *Event) { e.Actor.ID = "" }, false},
		{"unknown outcome", func(e *Event) { e.Outcome = "maybe" }, false},
		{"target ID without type", func(e *Event) { e.Target.Type = "" }, false},
		{"long actor ID", func(e *Event) { e.Actor.ID = strings.Repeat("x", 300) }, false},
		{"NUL in target", func(e *Event) { e.Target.ID = "a\x00b" }, false},
		{"invalid UTF-8", func(e *Event) { e.Target.ID = "\xff" }, false},
		{"unencodable details", func(e *Event) { e.Details = map[string]any{"f": func() {}} }, false},
		{"huge details", func(e *Event) { e.Details = map[string]any{"x": strings.Repeat("a", MaxDetailsBytes)} }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := validEvent()
			tt.mutate(&e)
			err := e.Validate()
			if (err == nil) != tt.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, tt.ok)
			}
			if err != nil && !errors.Is(err, ErrInvalidEvent) {
				t.Errorf("error %v does not wrap ErrInvalidEvent", err)
			}
			if got := (Nop{}).Record(t.Context(), e); (got == nil) != tt.ok {
				t.Errorf("Nop.Record() = %v", got)
			}
		})
	}
}

func TestEncodeDetailsIsCanonical(t *testing.T) {
	t.Parallel()
	a, err := encodeDetails(map[string]any{"b": 1, "a": []any{"x", 2.5}, "c": map[string]any{"z": 1, "y": nil}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":["x",2.5],"b":1,"c":{"y":null,"z":1}}`; a != want {
		t.Errorf("encodeDetails = %s, want %s", a, want)
	}
	if s, _ := encodeDetails(nil); s != "{}" {
		t.Errorf("nil details = %s", s)
	}
}

// TestCanonicalGolden pins format v1: changing the encoding would make
// every stored chain fail verification. Add a new format instead.
func TestCanonicalGolden(t *testing.T) {
	t.Parallel()
	r := record{
		Seq:            7,
		ID:             uuid.MustParse("0193e0b2-7c1a-7000-8000-00000000abcd"),
		OccurredAt:     time.Date(2026, 12, 15, 19, 45, 0, 123456789, time.FixedZone("CET", 3600)),
		ActorType:      "user",
		ActorID:        "u1",
		Action:         "role.grant",
		TargetType:     "group",
		TargetID:       "g1",
		Outcome:        "success",
		RequestID:      "req",
		TraceID:        "",
		Details:        `{"role":"editor"}`,
		PersonalDigest: "",
	}
	c := string(r.canonical())
	if !strings.Contains(c, "2026-12-15T18:45:00.123456Z") {
		t.Errorf("timestamp not normalised to UTC microseconds: %q", c)
	}
	if !strings.HasPrefix(c, "\x00\x00\x00\x0fkpivia-audit-v1\x00\x00\x00\x017") {
		t.Errorf("unexpected prefix: %q", c[:30])
	}
	got := hex.EncodeToString(r.computeHash(GenesisHash))
	const want = "dc40eeb489a41c5ea81c6292ba71cb5f693a211182de4f06458f9527111e9c05"
	if got != want {
		t.Errorf("hash = %s, want %s", got, want)
	}
}

func TestCanonicalUnambiguous(t *testing.T) {
	t.Parallel()
	a := record{ActorType: "user", ActorID: "ab", Action: "c.d"}
	b := record{ActorType: "user", ActorID: "a", Action: "bc.d"}
	if string(a.canonical()) == string(b.canonical()) {
		t.Error("different field splits encode identically")
	}
}

func TestPersonalDigest(t *testing.T) {
	t.Parallel()
	p := personal{Salt: []byte("0123456789abcdef"), ActorName: "ada", ClientIP: "192.0.2.1", UserAgent: "ua"}
	d := p.digest()
	if len(d) != 64 {
		t.Fatalf("digest %q", d)
	}
	q := p
	q.Salt = []byte("fedcba9876543210")
	if q.digest() == d {
		t.Error("salt does not change the digest")
	}
	q = p
	q.ClientIP = "192.0.2.2"
	if q.digest() == d {
		t.Error("IP does not change the digest")
	}
	if !(personal{}).empty() || p.empty() {
		t.Error("empty() wrong")
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()
	if got := truncate("héllo", 2); got != "h" {
		t.Errorf("truncate on rune boundary = %q", got)
	}
	if got := truncate("ok", 10); got != "ok" {
		t.Errorf("truncate short = %q", got)
	}
	if got := truncate("a\xffb", 10); got != "a�b" {
		t.Errorf("truncate invalid UTF-8 = %q", got)
	}
}

func TestFillFromContext(t *testing.T) {
	t.Parallel()
	ctx := requestid.NewContext(context.Background(), "req-1")
	tid, _ := trace.TraceIDFromHex("0123456789abcdef0123456789abcdef")
	sid, _ := trace.SpanIDFromHex("0123456789abcdef")
	ctx = trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid}))
	ctx = WithClient(ctx, Client{IP: "192.0.2.1", UserAgent: strings.Repeat("u", 1000)})
	now := time.Date(2026, 1, 2, 3, 4, 5, 999, time.UTC)

	e := validEvent()
	if err := fillFromContext(ctx, &e, func() time.Time { return now }); err != nil {
		t.Fatal(err)
	}
	if e.ID.Version() != 7 {
		t.Errorf("ID version %d, want 7", e.ID.Version())
	}
	if !e.OccurredAt.Equal(now.Truncate(time.Microsecond)) {
		t.Errorf("OccurredAt = %v", e.OccurredAt)
	}
	if e.RequestID != "req-1" || e.TraceID != tid.String() || e.Client.IP != "192.0.2.1" {
		t.Errorf("filled = %+v", e)
	}
	if len(e.Client.UserAgent) != maxUserAgentLen {
		t.Errorf("user agent not truncated: %d", len(e.Client.UserAgent))
	}

	// Explicit values win.
	e = validEvent()
	e.RequestID, e.Client = "mine", Client{IP: "198.51.100.1"}
	if err := fillFromContext(ctx, &e, time.Now); err != nil {
		t.Fatal(err)
	}
	if e.RequestID != "mine" || e.Client.IP != "198.51.100.1" {
		t.Errorf("explicit values overwritten: %+v", e)
	}
}

func TestMiddleware(t *testing.T) {
	t.Parallel()
	var got Client
	h := Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = ClientFromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "[2001:db8::1]:5555"
	req.Header.Set("User-Agent", "test-agent")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if got.IP != "2001:db8::1" || got.UserAgent != "test-agent" {
		t.Errorf("client = %+v", got)
	}
}
