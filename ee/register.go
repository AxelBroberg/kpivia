// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: LicenseRef-Kpivia-Commercial

//go:build !community

package ee

import "github.com/AxelBroberg/kpivia/internal/app"

// Register returns the app options that switch on the edition features. It is
// called once from cmd/kpivia at start-up. Features are still gated at run
// time by the offline licence key (internal/platform/license); without a valid
// key the server behaves as Community.
func Register() []app.Option {
	return nil
}
