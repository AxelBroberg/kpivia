// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestValidateAnalysis(t *testing.T) {
	steps := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprintf(`{"id":"s%d","op":"formula"}`, i)
		}
		return strings.Join(parts, ",")
	}
	valid := []string{
		`{"schemaVersion":1,"query":{"base":{}}}`,
		`{"schemaVersion":1,"query":{"base":{"modelId":"x"},"steps":[{"id":"a","op":"formula"},{"id":"b_2","op":"filter"},{"id":"g","op":"group"},{"id":"k","op":"keepGroups"},{"id":"p","op":"pivot"}]}}`,
		`{"schemaVersion":1,"query":{"base":{},"steps":[` + steps(MaxAnalysisSteps) + `]}}`,
	}
	for _, d := range valid {
		if err := ValidateAnalysis([]byte(d)); err != nil {
			t.Errorf("%.80s: unexpected error %v", d, err)
		}
	}
	invalid := map[string]string{
		"not json":       `nope`,
		"not an object":  `[]`,
		"no version":     `{"query":{"base":{}}}`,
		"wrong version":  `{"schemaVersion":2,"query":{"base":{}}}`,
		"no query":       `{"schemaVersion":1}`,
		"no base":        `{"schemaVersion":1,"query":{"steps":[]}}`,
		"base not obj":   `{"schemaVersion":1,"query":{"base":[]}}`,
		"base null":      `{"schemaVersion":1,"query":{"base":null}}`,
		"steps not list": `{"schemaVersion":1,"query":{"base":{},"steps":{}}}`,
		"bad id":         `{"schemaVersion":1,"query":{"base":{},"steps":[{"id":"A","op":"formula"}]}}`,
		"empty id":       `{"schemaVersion":1,"query":{"base":{},"steps":[{"id":"","op":"formula"}]}}`,
		"long id":        `{"schemaVersion":1,"query":{"base":{},"steps":[{"id":"a` + strings.Repeat("b", 63) + `","op":"formula"}]}}`,
		"dup id":         `{"schemaVersion":1,"query":{"base":{},"steps":[{"id":"a","op":"formula"},{"id":"a","op":"filter"}]}}`,
		"bad op":         `{"schemaVersion":1,"query":{"base":{},"steps":[{"id":"a","op":"drop"}]}}`,
		"no op":          `{"schemaVersion":1,"query":{"base":{},"steps":[{"id":"a"}]}}`,
		"too many steps": `{"schemaVersion":1,"query":{"base":{},"steps":[` + steps(MaxAnalysisSteps+1) + `]}}`,
		"too large":      `{"schemaVersion":1,"query":{"base":{"x":"` + strings.Repeat("a", MaxDefinitionSize) + `"}}}`,
	}
	for name, d := range invalid {
		if err := ValidateAnalysis([]byte(d)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}
