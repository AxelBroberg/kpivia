// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package uploads

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"

	conn "github.com/AxelBroberg/kpivia/internal/datasource/connectors/uploads"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads/queries"
)

// ownFile matches the files a load writes into a source's folder.
var ownFile = regexp.MustCompile(`^data-[0-9a-f]{32}\.duckdb(\.wal|\.tmp)?$`)

// RemoveFiles deletes what was uploaded into a data source that has just been
// deleted; database is its folder. Only files Kpivia wrote are removed, and
// none while another uploads source uses the same folder.
func (s *Service) RemoveFiles(ctx context.Context, id uuid.UUID, database string) error {
	if s.deps.DataDir == "" {
		return nil
	}
	dir, err := conn.Dir(s.deps.DataDir, database)
	if err != nil {
		return err
	}
	// Wait for a load into the source that is still writing.
	tx, err := s.deps.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := queries.New(tx).LockSource(ctx, id.String()); err != nil {
		return err
	}
	list, err := s.deps.Sources.List(ctx)
	if err != nil {
		return err
	}
	for _, src := range list {
		if src.Kind != conn.Kind || src.ID == id {
			continue
		}
		if other, err := conn.Dir(s.deps.DataDir, src.Database); err == nil && other == dir {
			return nil
		}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if name == conn.StagingDir || name == conn.CurrentName || strings.HasPrefix(name, ".current-") || ownFile.MatchString(name) {
			errs = append(errs, os.RemoveAll(filepath.Join(dir, name)))
		}
	}
	// The folder itself goes only if nothing else is in it.
	if left, err := os.ReadDir(dir); err == nil && len(left) == 0 {
		errs = append(errs, os.Remove(dir))
	}
	return errors.Join(errs...)
}
