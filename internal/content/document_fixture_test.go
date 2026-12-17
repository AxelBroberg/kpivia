// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"os"
	"testing"
)

// TestValidateDocumentFromDashboard checks that a dashboard converted by the
// web client (web/src/components/document/from-dashboard.ts, which writes this
// file in its own test) is a definition the server accepts: prompt filters
// resolve, limits hold and every block names a query that exists.
func TestValidateDocumentFromDashboard(t *testing.T) {
	raw, err := os.ReadFile("testdata/document_from_dashboard.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateDocument(raw); err != nil {
		t.Fatalf("converted dashboard rejected: %v", err)
	}
}
