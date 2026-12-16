// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !unix

package store

import "math"

// freeBytes cannot be determined on this platform; the free-disk guard is
// skipped and the quotas still apply.
func freeBytes(string) (int64, error) { return math.MaxInt64, nil }
