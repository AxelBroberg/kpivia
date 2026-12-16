// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package httpserver

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

func TestServeAndGracefulShutdown(t *testing.T) {
	cfg := config.Default().HTTP
	cfg.ShutdownTimeout = 5 * time.Second

	started := make(chan struct{})
	release := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "done")
	})
	s := New(cfg, discard, h)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- s.Serve(ctx, ln) }()

	// Start a slow request, then begin shutdown while it is in flight.
	type result struct {
		body string
		err  error
	}
	resc := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err != nil {
			resc <- result{err: err}
			return
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		resc <- result{string(b), err}
	}()
	<-started
	cancel()
	time.Sleep(50 * time.Millisecond)
	close(release)

	res := <-resc
	if res.err != nil || res.body != "done" {
		t.Fatalf("in-flight request: body=%q err=%v", res.body, res.err)
	}
	if err := <-runErr; err != nil {
		t.Fatalf("Serve: %v", err)
	}
}

func TestRunListenError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	cfg := config.Default().HTTP
	cfg.Addr = ln.Addr().String() // already in use
	err = New(cfg, discard, http.NotFoundHandler()).Run(context.Background())
	if err == nil {
		t.Fatal("want listen error")
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Errorf("want *net.OpError, got %T: %v", err, err)
	}
}
