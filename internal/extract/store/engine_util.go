// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package store

import (
	"errors"
	"io/fs"
	"strings"
)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func isExist(err error) bool { return errors.Is(err, fs.ErrExist) }

// redact removes encryption keys from an error message; DuckDB can echo the
// statement that failed.
func redact(err error, files []attachment) error {
	msg := err.Error()
	for _, f := range files {
		if len(f.key) > 0 {
			msg = strings.ReplaceAll(msg, string(f.key), "[redacted]")
		}
	}
	return errors.New(msg)
}
