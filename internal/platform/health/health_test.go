// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package health

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
)

func newTestRegistry(timeout time.Duration) *Registry {
	return NewRegistry(slog.New(slog.DiscardHandler), timeout)
}

func TestRunNoChecks(t *testing.T) {
	rep := newTestRegistry(0).Run(context.Background())
	if rep.Status != StatusOK || len(rep.Checks) != 0 {
		t.Fatalf("got %+v", rep)
	}
}

func TestRunMixed(t *testing.T) {
	r := newTestRegistry(50 * time.Millisecond)
	r.Register("ok", func(context.Context) error { return nil })
	r.Register("fails", func(context.Context) error { return errors.New("db down: secret-host:5432") })
	r.Register("slow", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	r.Register("panics", func(context.Context) error { panic("boom") })

	rep := r.Run(context.Background())
	if rep.Status != StatusUnavailable {
		t.Fatalf("status = %s, want unavailable", rep.Status)
	}
	want := []Result{
		{"ok", StatusOK},
		{"fails", StatusUnavailable},
		{"slow", StatusUnavailable},
		{"panics", StatusUnavailable},
	}
	if len(rep.Checks) != len(want) {
		t.Fatalf("got %d results, want %d", len(rep.Checks), len(want))
	}
	for i, w := range want {
		if rep.Checks[i] != w {
			t.Errorf("check %d = %+v, want %+v", i, rep.Checks[i], w)
		}
	}
}

func TestRegisterDuplicatePanics(t *testing.T) {
	r := newTestRegistry(0)
	r.Register("a", func(context.Context) error { return nil })
	defer func() {
		if recover() == nil {
			t.Error("want panic on duplicate name")
		}
	}()
	r.Register("a", func(context.Context) error { return nil })
}
