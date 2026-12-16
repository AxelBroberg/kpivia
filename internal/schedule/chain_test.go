// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/content"
)

type stubRunner struct {
	err    error
	runs   int
	warmed int
}

func (s *stubRunner) Run(context.Context, content.Item, int64) (*Table, error) {
	s.runs++
	return &Table{Rows: 1}, s.err
}

func (s *stubRunner) Warm(context.Context, content.Item, time.Duration) error {
	s.warmed++
	return s.err
}

func TestChain(t *testing.T) {
	skip, use := &stubRunner{err: ErrUnsupported}, &stubRunner{}
	c := Chain{skip, use}
	if tb, err := c.Run(t.Context(), content.Item{}, 10); err != nil || tb.Rows != 1 || skip.runs != 1 || use.runs != 1 {
		t.Fatalf("Run = %v, %v (skip %d, use %d)", tb, err, skip.runs, use.runs)
	}
	if err := c.Warm(t.Context(), content.Item{}, time.Minute); err != nil || use.warmed != 1 {
		t.Fatalf("Warm = %v (%d)", err, use.warmed)
	}

	// A real error stops the chain: a denied runner must not fall through to
	// another runner and run the question there.
	denied, never := &stubRunner{err: errors.New("denied")}, &stubRunner{}
	c = Chain{denied, never}
	if _, err := c.Run(t.Context(), content.Item{}, 10); err == nil || never.runs != 0 {
		t.Fatalf("error must stop the chain: %v (%d)", err, never.runs)
	}
	if err := c.Warm(t.Context(), content.Item{}, time.Minute); err == nil || never.warmed != 0 {
		t.Fatalf("warm error must stop the chain: %v (%d)", err, never.warmed)
	}
	if _, err := (Chain{skip}).Run(t.Context(), content.Item{}, 10); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("no runner handles it: %v", err)
	}
}
