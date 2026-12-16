// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build unix

package store

import "syscall"

// freeBytes returns the space available to unprivileged writers in dir's file
// system.
func freeBytes(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	// Field types differ between platforms, hence the conversions.
	return int64(st.Bavail) * int64(st.Bsize), nil //nolint:unconvert,gosec // block counts fit int64
}
