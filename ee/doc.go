// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: LicenseRef-Kpivia-Commercial

// Package ee holds the Business and Enterprise edition features of Kpivia. It
// is licensed separately from the rest of the repository (see LICENSE in this
// directory and docs/adr/0039-open-core-model.md).
//
// Rules: nothing under internal/ or cmd/ (other than the registration file
// cmd/kpivia/ee_register.go) may import this package, enforced by depguard;
// features reach the server only through Register. The community build tag
// leaves this package out of the binary altogether.
package ee
