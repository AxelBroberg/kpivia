// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"os"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// FuzzLoad checks that arbitrary input never panics the parser or validator.
func FuzzLoad(f *testing.F) {
	for _, name := range []string{"testdata/shop/orders.yaml", "testdata/shop/customers.yaml"} {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte("version: 1\nmodels: [{name: a, joins: [{model: a}], segments: [{filters: [{}]}]}]\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, issues := semantic.Load([]semantic.Source{{File: "f.yaml", Data: data}, {File: "g.yaml", Data: data}}, semantic.ValidateOptions{})
		if p == nil && !issues.HasErrors() {
			t.Fatal("nil project without errors")
		}
		for _, is := range issues {
			_ = is.String()
		}
	})
}
