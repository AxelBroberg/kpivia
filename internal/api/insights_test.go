// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/insight"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestInsightError(t *testing.T) {
	for _, err := range []error{
		fmt.Errorf("%w: both periods need a from before their to", insight.ErrInvalidRequest),
		fmt.Errorf("%w: average", insight.ErrNotAnalysable),
	} {
		var he *httpError
		if !errors.As(insightError(err), &he) || he.status != http.StatusUnprocessableEntity {
			t.Errorf("%v: %v", err, insightError(err))
		}
	}
	// Policy and query errors keep their own mapping further up.
	denied := fmt.Errorf("compile: %w", semantic.ErrPolicyDenied)
	if got := insightError(denied); !errors.Is(got, semantic.ErrPolicyDenied) {
		t.Errorf("policy error changed: %v", got)
	}
}

func TestDriverAnalysisToAPIHasNoNilLists(t *testing.T) {
	out := driverAnalysisToAPI(&insight.DriverResult{Measure: "m.x", Kind: "additive"})
	if out.Dimensions == nil || out.Skipped == nil {
		t.Fatal("lists must encode as [] not null")
	}
}
