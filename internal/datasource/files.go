// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"fmt"
	"path/filepath"
)

// ResolveDataFile confines a file-based source's database path to the
// server's data directory (Env.DataDir). name must be a relative path;
// symlinks are resolved before the check, so a link cannot point outside.
// engine names the connector in error messages.
func ResolveDataFile(dataDir, name, engine string) (string, error) {
	if dataDir == "" {
		return "", fmt.Errorf("%w: %s needs a data directory (KPIVIA_DATA_DIR)", ErrInvalidConfig, engine)
	}
	if name == "" {
		return "", fmt.Errorf("%w: database file is required", ErrInvalidConfig)
	}
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("%w: database file must be a relative path inside the data directory", ErrInvalidConfig)
	}
	root, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return "", fmt.Errorf("%w: data directory: %w", ErrInvalidConfig, err)
	}
	full, err := filepath.EvalSymlinks(filepath.Join(root, name))
	if err != nil {
		return "", fmt.Errorf("%w: database file %q not found", ErrInvalidConfig, name)
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%w: database file must be inside the data directory", ErrInvalidConfig)
	}
	return full, nil
}
