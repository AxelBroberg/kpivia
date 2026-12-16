// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import "testing"

func TestStoredQuestionSQL(t *testing.T) {
	if got, ok := storedQuestionSQL([]byte(`{"kind":"sql","dataSourceId":"d","sql":"SELECT 1"}`)); !ok || got.SQL != "SELECT 1" {
		t.Errorf("sql question = %+v, %v", got, ok)
	}
	if _, ok := storedQuestionSQL([]byte(`{"kind":"semantic","query":{}}`)); ok {
		t.Error("semantic question reported as SQL")
	}
	if _, ok := storedQuestionSQL(nil); ok {
		t.Error("empty definition reported as SQL")
	}
}
