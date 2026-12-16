// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"bufio"
	"context"
	"crypto/hmac"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
)

func sampleEvents() []Exported {
	at := time.Date(2026, 12, 15, 20, 0, 0, 123456000, time.UTC)
	return []Exported{
		{Seq: 1, ID: "0193e0b2-0000-7000-8000-000000000001", OccurredAt: at, Actor: ExportedActor{Type: "user", ID: "u1", Name: "ada"},
			Action: "auth.login", Outcome: "success", Details: json.RawMessage(`{}`), TraceID: "0123456789abcdef0123456789abcdef",
			Client: &ExportedClient{IP: "192.0.2.1"}, PrevHash: strings.Repeat("0", 64), Hash: strings.Repeat("a", 64)},
		{Seq: 2, ID: "0193e0b2-0000-7000-8000-000000000002", OccurredAt: at, Actor: ExportedActor{Type: "anonymous"},
			Action: "auth.login", Outcome: "failure", Details: json.RawMessage(`{"reason":"bad password"}`),
			PrevHash: strings.Repeat("a", 64), Hash: strings.Repeat("b", 64)},
	}
}

func TestValidateWebhookURL(t *testing.T) {
	t.Parallel()
	for u, ok := range map[string]bool{
		"https://siem.example.com/hook":    true,
		"http://127.0.0.1:9000/hook":       true,
		"http://[::1]/hook":                true,
		"http://localhost/hook":            true,
		"http://siem.example.com/hook":     false,
		"http://10.0.0.5/hook":             false,
		"ftp://siem.example.com":           false,
		"/relative":                        false,
		"https://user:secret@example.com/": true,
	} {
		err := ValidateWebhookURL(u)
		if (err == nil) != ok {
			t.Errorf("%s: %v, want ok=%v", u, err, ok)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("error echoes URL: %v", err)
		}
	}
	if _, err := NewWebhookSink("https://x.example.com", "short"); err == nil {
		t.Error("short secret accepted")
	}
}

func TestWebhookSink(t *testing.T) {
	t.Parallel()
	secret := strings.Repeat("k", 32)
	var (
		mu     sync.Mutex
		bodies [][]byte
		sigs   []string
		status = http.StatusNoContent
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		bodies, sigs = append(bodies, b), append(sigs, r.Header.Get(SignatureHeader))
		if r.Header.Get("Content-Type") != "application/json" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	s, err := NewWebhookSink(srv.URL+"/hook", secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1765828800, 0)
	s.now = func() time.Time { return now }
	if err := s.Send(t.Context(), sampleEvents()); err != nil {
		t.Fatal(err)
	}
	var got struct{ Events []Exported }
	if err := json.Unmarshal(bodies[0], &got); err != nil || len(got.Events) != 2 || got.Events[1].Outcome != "failure" {
		t.Fatalf("body %s: %v", bodies[0], err)
	}
	// The receiver can verify the signature.
	want := Sign([]byte(secret), bodies[0], now)
	if !hmac.Equal([]byte(sigs[0]), []byte(want)) || !strings.HasPrefix(sigs[0], "t=1765828800,v1=") {
		t.Errorf("signature %q, want %q", sigs[0], want)
	}
	if Sign([]byte(secret), append(bodies[0], ' '), now) == want {
		t.Error("signature does not cover the body")
	}

	mu.Lock()
	status = http.StatusInternalServerError
	mu.Unlock()
	if err := s.Send(t.Context(), sampleEvents()); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("5xx accepted: %v", err)
	}
	_ = s.Close()
}

func TestWebhookSinkDoesNotFollowRedirects(t *testing.T) {
	t.Parallel()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer target.Close()
	redirect := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer redirect.Close()
	s, err := NewWebhookSink(redirect.URL, strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), sampleEvents()); err == nil {
		t.Error("redirect treated as delivery")
	}
}

func TestSyslogFormat(t *testing.T) {
	t.Parallel()
	s, err := NewSyslogSink("tcp://127.0.0.1:601")
	if err != nil {
		t.Fatal(err)
	}
	s.hostname, s.procID = "host1", "42"
	evs := sampleEvents()
	msg, err := s.format(evs[0])
	if err != nil {
		t.Fatal(err)
	}
	const head = "<85>1 2026-12-15T20:00:00.123456Z host1 kpivia 42 auth.login - \uFEFF{"
	if !strings.HasPrefix(string(msg), head) {
		t.Errorf("message %q\nwant prefix %q", msg, head)
	}
	msg, _ = s.format(evs[1])
	if !strings.HasPrefix(string(msg), "<84>1 ") {
		t.Errorf("failure severity: %q", msg[:8])
	}
	for _, bad := range []string{"siem:514", "http://siem:514", "tcp://siem", "tcp://"} {
		if _, err := NewSyslogSink(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if got := printableASCII("a b\x00cé", 32); got != "abc" {
		t.Errorf("printableASCII = %q", got)
	}
}

func TestSyslogSinkTCP(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	got := make(chan []string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		r := bufio.NewReader(c)
		var msgs []string
		for range 2 {
			n, err := r.ReadString(' ')
			if err != nil {
				return
			}
			size, _ := strconv.Atoi(strings.TrimSpace(n))
			buf := make([]byte, size)
			if _, err := io.ReadFull(r, buf); err != nil {
				return
			}
			msgs = append(msgs, string(buf))
		}
		got <- msgs
	}()

	s, err := NewSyslogSink("tcp://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := s.Send(ctx, sampleEvents()); err != nil {
		t.Fatal(err)
	}
	select {
	case msgs := <-got:
		if len(msgs) != 2 || !strings.Contains(msgs[1], `"seq":2`) {
			t.Errorf("received %q", msgs)
		}
	case <-ctx.Done():
		t.Fatal("no messages received")
	}
}

func TestSyslogSinkUDP(t *testing.T) {
	t.Parallel()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pc.Close() }()
	s, err := NewSyslogSink("udp://" + pc.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if err := s.Send(t.Context(), sampleEvents()[:1]); err != nil {
		t.Fatal(err)
	}
	_ = pc.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 64<<10)
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(buf[:n]), "<85>1 ") {
		t.Errorf("datagram %q", buf[:n])
	}
}

// fakeLogExporter records what it was asked to export.
type fakeLogExporter struct {
	records []sdklog.Record
	err     error
}

func (f *fakeLogExporter) Export(_ context.Context, rs []sdklog.Record) error {
	for _, r := range rs {
		f.records = append(f.records, r.Clone())
	}
	return f.err
}
func (*fakeLogExporter) Shutdown(context.Context) error   { return nil }
func (*fakeLogExporter) ForceFlush(context.Context) error { return nil }

func TestOTLPSink(t *testing.T) {
	t.Parallel()
	exp := &fakeLogExporter{}
	s := NewOTLPSink(exp, resource.Empty())
	if err := s.Send(t.Context(), sampleEvents()); err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), sampleEvents()[:1]); err != nil {
		t.Fatal(err)
	}
	if len(exp.records) != 3 {
		t.Fatalf("exported %d records, want 3 (batches must not accumulate)", len(exp.records))
	}
	r := exp.records[1]
	if r.EventName() != "auth.login" || r.SeverityText() != "WARN" || !strings.Contains(r.Body().AsString(), `"seq":2`) {
		t.Errorf("record: %s %s %s", r.EventName(), r.SeverityText(), r.Body().AsString())
	}
	if exp.records[0].TraceID().String() != "0123456789abcdef0123456789abcdef" {
		t.Errorf("trace ID %s", exp.records[0].TraceID())
	}
	exp.err = io.ErrUnexpectedEOF
	if err := s.Send(t.Context(), sampleEvents()); err == nil {
		t.Error("export error swallowed")
	}
	if err := s.Close(); err != nil {
		t.Error(err)
	}
}
