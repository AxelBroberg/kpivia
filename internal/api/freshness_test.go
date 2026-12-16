// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/query"
)

func TestFreshnessOfDescribesTheExtract(t *testing.T) {
	if freshnessOf(&query.Execution{}) != nil {
		t.Fatal("a live query has no freshness")
	}
	id := uuid.New()
	at := time.Date(2026, 12, 16, 3, 0, 0, 0, time.FixedZone("x", 3600))
	f := freshnessOf(&query.Execution{Route: &query.Route{ExtractID: id, Generation: 4, RefreshedAt: at, MaxStaleness: 90 * time.Minute}})
	if f == nil || f.Mode != "extract" || f.ExtractID != id.String() || f.Generation != 4 || f.MaxStalenessSeconds != 5400 ||
		!f.RefreshedAt.Equal(at) || f.RefreshedAt.Location() != time.UTC {
		t.Fatalf("freshness: %+v", f)
	}
}
