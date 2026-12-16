// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package cache keeps query results so repeated queries (dashboards,
// refreshes) do not hit the data source again.
//
// Results live in two tiers: an in-memory LRU bounded by bytes, and
// optionally Parquet files in a directory (a local volume), also bounded by
// bytes. Entries expire after their TTL in both tiers.
//
// A Key covers the data source, the normalised statement, its arguments,
// the row limit and the policy context. The policy context is the caller's
// identity as far as row and column policies are concerned: two callers
// share an entry only if their policy contexts are equal, so a result is
// never served to someone whose policies could have produced a different
// one. Callers that cannot describe the policies precisely use a context
// unique to the caller.
//
// The memory tier is per process. Invalidation (InvalidateSource, Purge)
// clears this process's memory and the directory; other replicas keep
// their memory entries until the TTL ends.
package cache

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/util"
	"github.com/google/uuid"
)

// Options configure a Cache.
type Options struct {
	// MemoryBytes bounds the memory tier; 0 disables it.
	MemoryBytes int64
	// Dir holds the Parquet tier; empty disables it.
	Dir string
	// DiskBytes bounds the Parquet tier.
	DiskBytes int64
	// MaxEntryBytes is the largest result (in Arrow buffer bytes) kept.
	MaxEntryBytes int64
	// TTL is how long an entry is served when the caller sets none.
	TTL time.Duration
	// Logger receives tier errors; nil uses slog.Default.
	Logger *slog.Logger
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

// Key identifies a cached result. Build it with NewKey.
type Key struct {
	Source uuid.UUID
	hash   [32]byte
}

// String is the hex fingerprint of the key (without the source).
func (k Key) String() string { return hex.EncodeToString(k.hash[:]) }

// KeyInput is what a result depends on.
type KeyInput struct {
	Source  uuid.UUID
	SQL     string
	Args    []any
	MaxRows int64
	// Policy is the policy context; it must not be empty.
	Policy string
}

// ErrUncacheable means the request cannot be keyed (for example an argument
// type without a stable encoding). Run it without the cache.
var ErrUncacheable = errors.New("query is not cacheable")

// NewKey fingerprints a request. The statement is normalised only in ways
// that cannot change its meaning: surrounding whitespace and trailing
// semicolons are removed.
func NewKey(in KeyInput) (Key, error) {
	if in.Policy == "" || in.Source == uuid.Nil {
		return Key{}, ErrUncacheable
	}
	args, err := encodeArgs(in.Args)
	if err != nil {
		return Key{}, err
	}
	h := sha256.New()
	write := func(b []byte) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(b)))
		h.Write(n[:])
		h.Write(b)
	}
	write([]byte("kpivia.query.cache.v1"))
	write(in.Source[:])
	write([]byte(in.Policy))
	write([]byte(Normalise(in.SQL)))
	write(args)
	var mr [8]byte
	binary.BigEndian.PutUint64(mr[:], uint64(in.MaxRows)) // #nosec G115 -- bit pattern only
	write(mr[:])
	k := Key{Source: in.Source}
	copy(k.hash[:], h.Sum(nil))
	return k, nil
}

// Normalise trims what cannot affect a statement's result.
func Normalise(sql string) string {
	s := strings.TrimSpace(sql)
	for strings.HasSuffix(s, ";") {
		s = strings.TrimSpace(strings.TrimSuffix(s, ";"))
	}
	return s
}

func encodeArgs(args []any) ([]byte, error) {
	if len(args) == 0 {
		return nil, nil
	}
	typed := make([][2]any, len(args))
	for i, a := range args {
		switch v := a.(type) {
		case nil, bool, string, int, int8, int16, int32, int64, uint8, uint16, uint32, uint64, float32, float64:
			typed[i] = [2]any{fmt.Sprintf("%T", v), v}
		case time.Time:
			typed[i] = [2]any{"time", v.UTC().Format(time.RFC3339Nano)}
		case []byte:
			typed[i] = [2]any{"bytes", v}
		default:
			return nil, ErrUncacheable
		}
	}
	return json.Marshal(typed)
}

// Entry is a cached result. Its batches are retained by the cache; a
// reader gets its own references from Get and must Release them.
type Entry struct {
	Schema    *arrow.Schema
	Batches   []arrow.RecordBatch
	Rows      int64
	Truncated bool
	Bytes     int64
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Release drops the caller's references to the batches.
func (e *Entry) Release() {
	for _, b := range e.Batches {
		b.Release()
	}
}

func (e *Entry) retain() *Entry {
	for _, b := range e.Batches {
		b.Retain()
	}
	c := *e
	return &c
}

// Stats describes the cache.
type Stats struct {
	MemoryEntries int
	MemoryBytes   int64
	DiskEntries   int
	DiskBytes     int64
	Hits          int64
	Misses        int64
	TTL           time.Duration
	MemoryLimit   int64
	DiskLimit     int64
	DiskEnabled   bool
}

// Cache is safe for concurrent use. A nil *Cache is a disabled cache.
type Cache struct {
	opts   Options
	logger *slog.Logger
	now    func() time.Time

	mu    sync.Mutex
	lru   *list.List // of *item, most recent first
	items map[Key]*list.Element
	bytes int64

	disk *disk // nil: no Parquet tier

	hits, misses atomic.Int64
}

type item struct {
	key   Key
	entry *Entry
}

// New returns a cache. A zero TTL disables caching: New returns nil.
func New(opts Options) (*Cache, error) {
	if opts.TTL <= 0 || (opts.MemoryBytes <= 0 && opts.Dir == "") {
		return nil, nil
	}
	if opts.MaxEntryBytes <= 0 {
		opts.MaxEntryBytes = 64 << 20
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	c := &Cache{opts: opts, logger: opts.Logger, now: opts.Now, lru: list.New(), items: map[Key]*list.Element{}}
	if opts.Dir != "" {
		d, err := openDisk(opts.Dir, opts.DiskBytes, opts.Now)
		if err != nil {
			return nil, err
		}
		c.disk = d
	}
	return c, nil
}

// TTL is the default time to live.
func (c *Cache) TTL() time.Duration {
	if c == nil {
		return 0
	}
	return c.opts.TTL
}

// MaxEntryBytes is the largest result kept.
func (c *Cache) MaxEntryBytes() int64 {
	if c == nil {
		return 0
	}
	return c.opts.MaxEntryBytes
}

// Get returns a live entry, with batches retained for the caller.
func (c *Cache) Get(ctx context.Context, k Key) (*Entry, bool) {
	if c == nil {
		return nil, false
	}
	now := c.now()
	c.mu.Lock()
	if el, ok := c.items[k]; ok {
		it := el.Value.(*item)
		if now.Before(it.entry.ExpiresAt) {
			c.lru.MoveToFront(el)
			e := it.entry.retain()
			c.mu.Unlock()
			c.hits.Add(1)
			return e, true
		}
		c.removeLocked(el)
	}
	c.mu.Unlock()
	if c.disk != nil {
		e, err := c.disk.get(ctx, k)
		if err != nil {
			c.logger.WarnContext(ctx, "read cached query result", slog.Any("error", err))
		}
		if e != nil {
			c.hits.Add(1)
			c.putMemory(k, e.retain())
			return e, true
		}
	}
	c.misses.Add(1)
	return nil, false
}

// Put stores a result. It takes over the caller's references to the
// batches. Results above MaxEntryBytes are dropped.
func (c *Cache) Put(ctx context.Context, k Key, e *Entry) {
	if c == nil {
		e.Release()
		return
	}
	if e.Bytes == 0 {
		for _, b := range e.Batches {
			e.Bytes += util.TotalRecordSize(b)
		}
	}
	if e.Bytes > c.opts.MaxEntryBytes || !e.ExpiresAt.After(c.now()) {
		e.Release()
		return
	}
	if c.disk != nil {
		if err := c.disk.put(k, e); err != nil {
			c.logger.WarnContext(ctx, "write cached query result", slog.Any("error", err))
		}
	}
	c.putMemory(k, e)
}

func (c *Cache) putMemory(k Key, e *Entry) {
	if c.opts.MemoryBytes <= 0 || e.Bytes > c.opts.MemoryBytes {
		e.Release()
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[k]; ok {
		c.removeLocked(el)
	}
	c.items[k] = c.lru.PushFront(&item{key: k, entry: e})
	c.bytes += e.Bytes
	for c.bytes > c.opts.MemoryBytes {
		c.removeLocked(c.lru.Back())
	}
}

func (c *Cache) removeLocked(el *list.Element) {
	it := c.lru.Remove(el).(*item)
	delete(c.items, it.key)
	c.bytes -= it.entry.Bytes
	it.entry.Release()
}

// InvalidateSource drops every entry of a data source, for example after
// its connection settings changed.
func (c *Cache) InvalidateSource(ctx context.Context, source uuid.UUID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	for el := c.lru.Front(); el != nil; {
		next := el.Next()
		if el.Value.(*item).key.Source == source {
			c.removeLocked(el)
		}
		el = next
	}
	c.mu.Unlock()
	if c.disk != nil {
		if err := c.disk.removeSource(source); err != nil {
			c.logger.WarnContext(ctx, "invalidate cached query results", slog.Any("error", err))
		}
	}
}

// Purge drops every entry.
func (c *Cache) Purge(ctx context.Context) {
	if c == nil {
		return
	}
	c.mu.Lock()
	for c.lru.Len() > 0 {
		c.removeLocked(c.lru.Back())
	}
	c.mu.Unlock()
	if c.disk != nil {
		if err := c.disk.purge(); err != nil {
			c.logger.WarnContext(ctx, "purge cached query results", slog.Any("error", err))
		}
	}
}

// Sweep removes expired entries from both tiers.
func (c *Cache) Sweep(ctx context.Context) {
	if c == nil {
		return
	}
	now := c.now()
	c.mu.Lock()
	for el := c.lru.Front(); el != nil; {
		next := el.Next()
		if !now.Before(el.Value.(*item).entry.ExpiresAt) {
			c.removeLocked(el)
		}
		el = next
	}
	c.mu.Unlock()
	if c.disk != nil {
		if err := c.disk.sweep(); err != nil {
			c.logger.WarnContext(ctx, "sweep cached query results", slog.Any("error", err))
		}
	}
}

// Run sweeps expired entries every interval until ctx ends.
func (c *Cache) Run(ctx context.Context) error {
	if c == nil {
		<-ctx.Done()
		return nil
	}
	interval := min(c.opts.TTL, time.Minute)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			c.Sweep(ctx)
		}
	}
}

// Stats reports sizes and hit counts.
func (c *Cache) Stats() Stats {
	if c == nil {
		return Stats{}
	}
	c.mu.Lock()
	s := Stats{
		MemoryEntries: c.lru.Len(), MemoryBytes: c.bytes, TTL: c.opts.TTL,
		MemoryLimit: c.opts.MemoryBytes, Hits: c.hits.Load(), Misses: c.misses.Load(),
	}
	c.mu.Unlock()
	if c.disk != nil {
		s.DiskEnabled = true
		s.DiskLimit = c.opts.DiskBytes
		s.DiskEntries, s.DiskBytes = c.disk.stats()
	}
	return s
}
