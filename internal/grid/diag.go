// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/AxelBroberg/kpivia/internal/grid/formula"
)

// Diagnostic is a problem with a formula or step, in plain language. Start
// and End are UTF-16 offsets into the formula text of Field.
type Diagnostic struct {
	Severity   string `json:"severity"` // "error", "warning" or "info"
	Code       string `json:"code"`
	Message    string `json:"message"`
	Field      string `json:"field,omitempty"`
	Start      int    `json:"start,omitempty"`
	End        int    `json:"end,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Error makes a Diagnostic usable as an error.
func (d *Diagnostic) Error() string { return d.Message }

// StepError reports the first step that failed to compile.
type StepError struct {
	StepID string
	Diag   *Diagnostic
}

func (e *StepError) Error() string { return fmt.Sprintf("step %q: %s", e.StepID, e.Diag.Message) }

// Unwrap returns the diagnostic.
func (e *StepError) Unwrap() error { return e.Diag }

func errAt(p formula.Pos, code, format string, args ...any) *Diagnostic {
	return &Diagnostic{Severity: "error", Code: code, Message: fmt.Sprintf(format, args...), Start: p.Start, End: p.End}
}

func fromParse(e *formula.Error) *Diagnostic {
	return &Diagnostic{Severity: "error", Code: e.Code, Message: e.Msg, Start: e.P.Start, End: e.P.End, Suggestion: e.Suggestion}
}

// closest returns the candidate most similar to name, or "" when none is
// close enough to be a plausible typo.
func closest(name string, candidates []string) string {
	best, bestD := "", 1<<30
	lower := strings.ToLower(name)
	for _, c := range candidates {
		if d := levenshtein(lower, strings.ToLower(c)); d < bestD {
			best, bestD = c, d
		}
	}
	limit := max(1, utf8.RuneCountInString(name)/3)
	if bestD > limit {
		return ""
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
