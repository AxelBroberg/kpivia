// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"testing"
	"time"
)

func TestDirectoryLimiter(t *testing.T) {
	var l directoryLimiter
	now := time.Unix(1_000_000, 0)
	for i := range directoryBurst {
		if !l.allow("a", now) {
			t.Fatalf("request %d within the burst was refused", i)
		}
	}
	if l.allow("a", now) {
		t.Fatal("request over the burst was allowed")
	}
	if !l.allow("b", now) {
		t.Fatal("another caller shares the bucket")
	}
	if !l.allow("a", now.Add(2*time.Second)) {
		t.Fatal("tokens do not refill")
	}
}
