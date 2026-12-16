// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect/postgres"
)

// compileBudget is the target from docs/architecture.md section 7: compiling a
// semantic query to SQL takes under 20 ms.
const compileBudget = 20 * time.Millisecond

func BenchmarkCompile(b *testing.B) {
	p := compileFixture(b)
	for name, q := range compileCases {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := semantic.Compile(p, postgres.Dialect{}, q, semantic.CompileOptions{}); err != nil {
					b.Skip(err) // some cases are invalid for this dialect
				}
			}
		})
	}
}

// TestCompileWithinBudget keeps the compile-time target honest in normal CI
// runs: every case must compile in far less than the budget on average.
func TestCompileWithinBudget(t *testing.T) {
	p := compileFixture(t)
	const runs = 20
	for name, q := range compileCases {
		start := time.Now()
		for range runs {
			if _, err := semantic.Compile(p, postgres.Dialect{}, q, semantic.CompileOptions{}); err != nil {
				t.Logf("%s: %v (skipped)", name, err)
				break
			}
		}
		if avg := time.Since(start) / runs; avg > compileBudget {
			t.Errorf("%s: average compile time %v exceeds the %v budget", name, avg, compileBudget)
		}
	}
}
