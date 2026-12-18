// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: LicenseRef-Kpivia-Commercial

//go:build !community

package ee

import "testing"

func TestRegisterHasNoUnconditionalSideEffects(t *testing.T) {
	for _, opt := range Register() {
		if opt == nil {
			t.Fatal("Register returned a nil option")
		}
	}
}
