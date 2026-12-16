// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"testing"

	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

func TestTableRowsKeysByColumnName(t *testing.T) {
	tbl := &schedule.Table{
		Columns: []query.Column{{Name: "customer"}, {Name: "amount"}},
		Data:    [][]any{{"A", "B"}, {1.5, 2.5}},
	}
	rows := tableRows(tbl)
	if len(rows) != 2 || rows[1]["customer"] != "B" || rows[0]["amount"] != 1.5 {
		t.Fatalf("rows = %v", rows)
	}
	if got := tableRows(&schedule.Table{}); len(got) != 0 {
		t.Fatalf("empty table gave %v", got)
	}
}
