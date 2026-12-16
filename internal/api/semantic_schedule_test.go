// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"errors"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

func TestSemanticRunnerFailsClosed(t *testing.T) {
	r := NewSemanticRunner(Deps{})
	sql := content.Item{Definition: []byte(`{"kind":"sql","dataSourceId":"x","sql":"select 1"}`)}
	if _, err := r.Run(t.Context(), sql, 10); !errors.Is(err, schedule.ErrUnsupported) {
		t.Errorf("SQL question: %v", err)
	}
	if err := r.Warm(t.Context(), sql, time.Minute); !errors.Is(err, schedule.ErrUnsupported) {
		t.Errorf("SQL question warm: %v", err)
	}
	sem := content.Item{Definition: []byte(`{"kind":"semantic","modelId":"m","query":{"measures":["orders.revenue"]}}`)}
	// Without a semantic store, queries or a user, nothing runs.
	if _, err := r.Run(t.Context(), sem, 10); err == nil || errors.Is(err, schedule.ErrUnsupported) {
		t.Errorf("unconfigured runner must fail, not skip: %v", err)
	}
	if err := r.Warm(t.Context(), sem, time.Minute); err == nil || errors.Is(err, schedule.ErrUnsupported) {
		t.Errorf("unconfigured warm must fail, not skip: %v", err)
	}
	if _, err := r.Run(t.Context(), content.Item{Definition: []byte(`{`)}, 10); err == nil {
		t.Error("bad definition must fail")
	}
}
