// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/arrow/util"
	"github.com/apache/arrow-go/v18/parquet"
	"github.com/apache/arrow-go/v18/parquet/compress"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"
	"github.com/google/uuid"
)

// metaKey is the Parquet key-value metadata entry holding what the Arrow
// schema round trip does not keep, and the entry's own fields.
const metaKey = "kpivia.cache"

type fileMeta struct {
	Created    time.Time `json:"created"`
	Truncated  bool      `json:"truncated"`
	Rows       int64     `json:"rows"`
	SchemaMeta kv        `json:"schemaMeta"`
	FieldMeta  []kv      `json:"fieldMeta"`
}

type kv struct {
	Keys   []string `json:"k,omitempty"`
	Values []string `json:"v,omitempty"`
}

func toKV(m arrow.Metadata) kv { return kv{Keys: m.Keys(), Values: m.Values()} }

func (m kv) metadata() arrow.Metadata { return arrow.NewMetadata(m.Keys, m.Values) }

// disk is the Parquet tier: <dir>/<source>/<key>.parquet, one file per
// entry, readable only by the server's user. A file's modification time is
// its expiry, so expiry survives restarts without reading the file. All
// file operations go through an os.Root, so nothing outside dir is touched
// even if its contents are replaced with symlinks.
type disk struct {
	root  *os.Root
	limit int64
	now   func() time.Time

	mu    sync.Mutex
	files map[string]diskFile // slash path relative to root -> info
	bytes int64
}

type diskFile struct {
	size    int64
	expires time.Time
}

func openDisk(dir string, limit int64, now func() time.Time) (*disk, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("query cache directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("query cache directory: %w", err)
	}
	d := &disk{root: root, limit: limit, now: now, files: map[string]diskFile{}}
	var stale []string
	err = fs.WalkDir(root.FS(), ".", func(path string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case de.IsDir():
			return nil
		case strings.HasSuffix(path, ".tmp"):
			stale = append(stale, path) // left over from a crash
			return nil
		case !strings.HasSuffix(path, ".parquet"):
			return nil
		}
		info, err := de.Info()
		if err != nil {
			return err
		}
		d.files[path] = diskFile{size: info.Size(), expires: info.ModTime()}
		d.bytes += info.Size()
		return nil
	})
	for _, p := range stale {
		err = errors.Join(err, root.Remove(p))
	}
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("query cache directory: %w", err)
	}
	return d, d.sweep()
}

func sourceDir(source uuid.UUID) string { return source.String() }

func (d *disk) path(k Key) string {
	return path.Join(sourceDir(k.Source), k.String()+".parquet")
}

func (d *disk) put(k Key, e *Entry) error {
	if d.limit > 0 && e.Bytes > d.limit {
		return nil
	}
	name := d.path(k)
	if err := d.root.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return err
	}
	tmpName := path.Join(path.Dir(name), hex.EncodeToString(rnd[:])+".tmp")
	tmp, err := d.root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = d.root.Remove(tmpName) }()
	// The Parquet writer closes its sink, which closes tmp.
	if err := writeParquet(tmp, e); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := d.root.Chtimes(tmpName, e.ExpiresAt, e.ExpiresAt); err != nil {
		return err
	}
	info, err := d.root.Stat(tmpName)
	if err != nil {
		return err
	}
	if err := d.root.Rename(tmpName, name); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.forgetLocked(name)
	d.files[name] = diskFile{size: info.Size(), expires: e.ExpiresAt}
	d.bytes += info.Size()
	return d.evictLocked()
}

func writeParquet(f *os.File, e *Entry) error {
	fm := fileMeta{Created: e.CreatedAt.UTC(), Truncated: e.Truncated, Rows: e.Rows, SchemaMeta: toKV(e.Schema.Metadata())}
	for _, fld := range e.Schema.Fields() {
		fm.FieldMeta = append(fm.FieldMeta, toKV(fld.Metadata))
	}
	meta, err := json.Marshal(fm)
	if err != nil {
		return err
	}
	props := parquet.NewWriterProperties(parquet.WithCompression(compress.Codecs.Zstd))
	w, err := pqarrow.NewFileWriter(e.Schema, f, props, pqarrow.NewArrowWriterProperties(pqarrow.WithStoreSchema()))
	if err != nil {
		return err
	}
	for _, b := range e.Batches {
		if err := w.WriteBuffered(b); err != nil {
			_ = w.Close()
			return err
		}
	}
	if err := w.AppendKeyValueMetadata(metaKey, string(meta)); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func (d *disk) get(ctx context.Context, k Key) (*Entry, error) {
	name := d.path(k)
	d.mu.Lock()
	info, ok := d.files[name]
	d.mu.Unlock()
	if !ok {
		return nil, nil
	}
	if !d.now().Before(info.expires) {
		d.remove(name)
		return nil, nil
	}
	f, err := d.root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		d.remove(name)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	e, err := readParquet(ctx, f)
	if err != nil {
		d.remove(name) // unreadable: drop it rather than fail every time
		return nil, err
	}
	e.ExpiresAt = info.expires
	return e, nil
}

func readParquet(ctx context.Context, f *os.File) (*Entry, error) {
	pr, err := file.NewParquetReader(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = pr.Close() }()
	raw := pr.MetaData().KeyValueMetadata().FindValue(metaKey)
	if raw == nil {
		return nil, errors.New("cache metadata missing")
	}
	var fm fileMeta
	if err := json.Unmarshal([]byte(*raw), &fm); err != nil {
		return nil, fmt.Errorf("cache metadata: %w", err)
	}
	fr, err := pqarrow.NewFileReader(pr, pqarrow.ArrowReadProperties{}, memory.DefaultAllocator)
	if err != nil {
		return nil, err
	}
	tbl, err := fr.ReadTable(ctx)
	if err != nil {
		return nil, err
	}
	defer tbl.Release()
	read := tbl.Schema().Fields()
	if len(read) != len(fm.FieldMeta) {
		return nil, errors.New("cache metadata does not match the file")
	}
	fields := make([]arrow.Field, len(read))
	for i, fld := range read {
		fld.Metadata = fm.FieldMeta[i].metadata()
		fields[i] = fld
	}
	sm := fm.SchemaMeta.metadata()
	e := &Entry{Schema: arrow.NewSchema(fields, &sm), CreatedAt: fm.Created, Truncated: fm.Truncated, Rows: fm.Rows}
	tr := array.NewTableReader(tbl, 64*1024)
	defer tr.Release()
	for tr.Next() {
		rec := tr.RecordBatch()
		b := array.NewRecordBatch(e.Schema, rec.Columns(), rec.NumRows())
		e.Batches = append(e.Batches, b)
		e.Bytes += util.TotalRecordSize(b)
	}
	if err := tr.Err(); err != nil {
		e.Release()
		return nil, err
	}
	return e, nil
}

func (d *disk) remove(name string) {
	_ = d.root.Remove(name)
	d.mu.Lock()
	d.forgetLocked(name)
	d.mu.Unlock()
}

func (d *disk) forgetLocked(name string) {
	if f, ok := d.files[name]; ok {
		d.bytes -= f.size
		delete(d.files, name)
	}
}

// evictLocked removes the files closest to expiry until the tier fits.
func (d *disk) evictLocked() error {
	if d.limit <= 0 || d.bytes <= d.limit {
		return nil
	}
	names := make([]string, 0, len(d.files))
	for n := range d.files {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return d.files[names[i]].expires.Before(d.files[names[j]].expires) })
	var errs []error
	for _, n := range names {
		if d.bytes <= d.limit {
			break
		}
		if err := d.root.Remove(n); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
		d.forgetLocked(n)
	}
	return errors.Join(errs...)
}

func (d *disk) sweep() error {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	for n, f := range d.files {
		if now.Before(f.expires) {
			continue
		}
		if err := d.root.Remove(n); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
		d.forgetLocked(n)
	}
	return errors.Join(errs...)
}

func (d *disk) removeSource(source uuid.UUID) error {
	dir := sourceDir(source)
	d.mu.Lock()
	defer d.mu.Unlock()
	for n := range d.files {
		if path.Dir(n) == dir {
			d.forgetLocked(n)
		}
	}
	return d.root.RemoveAll(dir)
}

func (d *disk) purge() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	entries, err := fs.ReadDir(d.root.FS(), ".")
	if err != nil {
		return err
	}
	var errs []error
	for _, de := range entries {
		if _, err := uuid.Parse(de.Name()); err != nil || !de.IsDir() {
			continue // only remove what the cache created
		}
		errs = append(errs, d.root.RemoveAll(de.Name()))
	}
	d.files = map[string]diskFile{}
	d.bytes = 0
	return errors.Join(errs...)
}

func (d *disk) stats() (int, int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.files), d.bytes
}
