// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package pdf

import (
	"testing"

	"github.com/AxelBroberg/kpivia/internal/report/layout"
)

func TestRenderStatusIcons(t *testing.T) {
	var items []layout.Item
	for i, status := range []string{"good", "warning", "serious", "critical"} {
		items = append(items, layout.Item{Kind: layout.KindText, Icon: status, Text: "1 234", Align: []string{"left", "right", "centre", "right"}[i], X: 10, Y: 10 + float64(i)*8, W: 40, H: 6, Fill: "#f8e6e6"})
	}
	out, err := Render([]layout.Page{{Number: 1, Width: 210, Height: 297, Items: items}}, Meta{Title: "Status"})
	if err != nil || len(out) == 0 {
		t.Fatalf("render: %v", err)
	}
}
