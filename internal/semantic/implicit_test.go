// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic_test

import (
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestSanitiseName(t *testing.T) {
	cases := map[string]string{
		"Orders":                "orders",
		"order items":           "order_items",
		"2024_sales":            "t_2024_sales",
		"Ünïcode-Tåble":         "n_code_t_ble",
		"__x__":                 "x",
		"":                      "t",
		"!!!":                   "t",
		strings.Repeat("a", 80): strings.Repeat("a", 63),
	}
	for in, want := range cases {
		got := semantic.SanitiseName(in)
		if got != want || !semantic.ValidName(got) {
			t.Errorf("SanitiseName(%q) = %q, want %q (valid %v)", in, got, want, semantic.ValidName(got))
		}
	}
}

func TestImplicitModel(t *testing.T) {
	m := semantic.ImplicitModel("dw", semantic.TableRef{Schema: "Sales", Name: "Order Items"}, []semantic.Column{
		{Name: "ID", Type: semantic.TypeInteger},
		{Name: "order_id", Type: semantic.TypeInteger},
		{Name: "Amount", Type: semantic.TypeDecimal},
		{Name: "amount", Type: semantic.TypeFloat},
		{Name: "count", Type: semantic.TypeInteger},
		{Name: "created", Type: semantic.TypeTimestampTZ},
		{Name: "blob", Type: "bytea"},
	})
	p := &semantic.Project{Version: semantic.CurrentVersion, Models: []*semantic.Model{m}}
	if issues := semantic.Validate(p, semantic.ValidateOptions{}); issues.HasErrors() {
		t.Fatalf("implicit model invalid: %v", issues.Err())
	}
	if m.Name != "order_items" || m.Table.Schema != "Sales" {
		t.Errorf("model = %s %+v", m.Name, m.Table)
	}
	var dims, measures []string
	for _, d := range m.Dimensions {
		dims = append(dims, d.Name+":"+d.Column)
	}
	for _, x := range m.Measures {
		measures = append(measures, x.Name)
	}
	if got := strings.Join(dims, " "); got != "id:ID order_id:order_id amount:Amount amount_2:amount count:count created:created blob:blob" {
		t.Errorf("dimensions = %s", got)
	}
	if got := strings.Join(measures, " "); got != "count_2 sum_amount sum_amount_2 sum_count" {
		t.Errorf("measures = %s", got)
	}
}
