// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package uploads

// Pending uploads let a client send a large file in pieces, for proxies that
// cap the size of one request (Cloudflare's free plan stops at 100 MB). The
// pieces are appended to a file in the source's staging directory, which is
// then previewed or loaded like a file sent in one request.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	conn "github.com/AxelBroberg/kpivia/internal/datasource/connectors/uploads"
)

const (
	// MaxPieceBytes bounds one piece of a pending upload.
	MaxPieceBytes = 64 << 20
	// pendingTTL is how long an untouched pending upload is kept.
	pendingTTL = 6 * time.Hour
	// maxPending bounds the pending uploads of one source.
	maxPending = 20

	pendingPrefix = "pending-"
)

var (
	// ErrOffset means that a piece does not continue the file.
	ErrOffset = errors.New("the piece does not continue the upload")
	// ErrNoPending means that the pending upload does not exist or has expired.
	ErrNoPending = errors.New("upload not found; it may have expired, so choose the file again")
	// ErrBusy means that the source has too many unfinished uploads.
	ErrBusy = errors.New("too many unfinished uploads for this data source; try again later")
)

func (s *Service) stagingDir(ctx context.Context, id uuid.UUID) (string, error) {
	if !available {
		return "", ErrUnavailable
	}
	dir, err := s.sourceDir(ctx, id)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, conn.StagingDir), nil
}

// BeginPending starts a pending upload of size bytes and returns its id.
func (s *Service) BeginPending(ctx context.Context, id uuid.UUID, fileName string, size int64) (uuid.UUID, error) {
	if _, err := DetectFormat(fileName); err != nil {
		return uuid.Nil, err
	}
	if size > s.deps.MaxBytes {
		return uuid.Nil, s.tooLarge()
	}
	staging, err := s.stagingDir(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return uuid.Nil, err
	}
	left, _, err := sweepPending(staging, time.Now())
	if err != nil {
		return uuid.Nil, err
	}
	if left >= maxPending {
		return uuid.Nil, ErrBusy
	}
	upload, err := uuid.NewRandom()
	if err != nil {
		return uuid.Nil, err
	}
	f, err := os.OpenFile(filepath.Join(staging, pendingPrefix+upload.String()), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- name built here
	if err != nil {
		return uuid.Nil, err
	}
	return upload, f.Close()
}

// WritePending writes a piece at offset and returns the bytes received so
// far. A piece may be sent again (offset at or before the end), but must not
// leave a gap.
func (s *Service) WritePending(ctx context.Context, id, upload uuid.UUID, offset int64, r io.Reader) (int64, error) {
	staging, err := s.stagingDir(ctx, id)
	if err != nil {
		return 0, err
	}
	path := filepath.Join(staging, pendingPrefix+upload.String())
	f, err := os.OpenFile(path, os.O_WRONLY, 0o600) // #nosec G304 -- name built from a UUID
	if errors.Is(err, fs.ErrNotExist) {
		return 0, ErrNoPending
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if offset < 0 || offset > info.Size() {
		return 0, ErrOffset
	}
	_, others, err := sweepPending(staging, time.Now())
	if err != nil {
		return 0, err
	}
	// All unfinished uploads of a source share twice the file limit, so they
	// cannot fill the disk.
	limit := min(s.deps.MaxBytes-offset, 2*s.deps.MaxBytes-(others-info.Size())-offset, MaxPieceBytes)
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.Copy(f, io.LimitReader(r, max(limit, 0)+1))
	if err == nil && n > limit {
		err = s.tooLarge()
	}
	if err != nil {
		// Drop the partial piece so that it can be sent again.
		_ = f.Truncate(offset)
		return 0, err
	}
	if err := f.Truncate(offset + n); err != nil {
		return 0, err
	}
	return offset + n, f.Close()
}

// StagePending stages a completed pending upload, which stays until
// DiscardPending or expiry so that it can be previewed and then loaded.
func (s *Service) StagePending(ctx context.Context, id, upload uuid.UUID, fileName string) (*Staged, error) {
	staging, err := s.stagingDir(ctx, id)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(staging, pendingPrefix+upload.String())) // #nosec G304 -- name built from a UUID
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoPending
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return s.Stage(ctx, id, fileName, f)
}

// DiscardPending removes a pending upload.
func (s *Service) DiscardPending(ctx context.Context, id, upload uuid.UUID) error {
	staging, err := s.stagingDir(ctx, id)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(staging, pendingPrefix+upload.String()))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Service) tooLarge() error {
	return fmt.Errorf("%w: the limit is %d MB", ErrTooLarge, s.deps.MaxBytes>>20)
}

// sweepPending removes expired pending uploads and returns how many are left
// and their total size.
func sweepPending(staging string, now time.Time) (count int, size int64, err error) {
	entries, err := os.ReadDir(staging)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), pendingPrefix) {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		if now.Sub(info.ModTime()) > pendingTTL {
			if err := os.Remove(filepath.Join(staging, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return 0, 0, err
			}
			continue
		}
		count++
		size += info.Size()
	}
	return count, size, nil
}

// expirePending removes abandoned pending uploads of every source.
func (s *Service) expirePending(ctx context.Context) error {
	if !available || s.deps.DataDir == "" {
		return nil
	}
	list, err := s.deps.Sources.List(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, src := range list {
		if src.Kind != conn.Kind {
			continue
		}
		dir, err := conn.Dir(s.deps.DataDir, src.Database)
		if err == nil {
			_, _, err = sweepPending(filepath.Join(dir, conn.StagingDir), time.Now())
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
