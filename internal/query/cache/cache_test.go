// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package cache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/decimal128"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/arrow/util"
	"github.com/google/uuid"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func entry(t *testing.T, mem memory.Allocator, now time.Time, ttl time.Duration, vals ...int64) *Entry {
	t.Helper()
	md := arrow.NewMetadata([]string{"source"}, []string{"test"})
	schema := arrow.NewSchema([]arrow.Field{
		{Name: "n", Type: arrow.PrimitiveTypes.Int64, Nullable: true,
			Metadata: arrow.NewMetadata([]string{"kpivia.type"}, []string{"integer"})},
	}, &md)
	b := array.NewRecordBuilder(mem, schema)
	defer b.Release()
	b.Field(0).(*array.Int64Builder).AppendValues(vals, nil)
	rec := b.NewRecordBatch()
	return &Entry{
		Schema: schema, Batches: []arrow.RecordBatch{rec}, Rows: int64(len(vals)),
		Truncated: true, CreatedAt: now, ExpiresAt: now.Add(ttl),
	}
}

func values(e *Entry) []int64 {
	var out []int64
	for _, b := range e.Batches {
		out = append(out, b.Column(0).(*array.Int64).Int64Values()...)
	}
	return out
}

func key(t *testing.T, src uuid.UUID, policy, sql string) Key {
	t.Helper()
	k, err := NewKey(KeyInput{Source: src, Policy: policy, SQL: sql})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestKeySeparatesPolicyContexts(t *testing.T) {
	src := uuid.New()
	base := KeyInput{Source: src, Policy: "user:a", SQL: "select 1", Args: []any{int64(1)}, MaxRows: 10}
	k0, err := NewKey(base)
	if err != nil {
		t.Fatal(err)
	}
	same := base
	same.SQL = "  select 1 ;; \n"
	if k, _ := NewKey(same); k != k0 {
		t.Error("normalisation: surrounding whitespace and semicolons changed the key")
	}
	for name, mod := range map[string]func(*KeyInput){
		"policy":  func(in *KeyInput) { in.Policy = "user:b" },
		"source":  func(in *KeyInput) { in.Source = uuid.New() },
		"sql":     func(in *KeyInput) { in.SQL = "select  1" },
		"args":    func(in *KeyInput) { in.Args = []any{"1"} },
		"maxRows": func(in *KeyInput) { in.MaxRows = 11 },
		// The length prefix keeps fields from running into each other.
		"boundary": func(in *KeyInput) { in.Policy = "user:aselect 1"; in.SQL = "" },
	} {
		in := base
		mod(&in)
		if k, err := NewKey(in); err == nil && k == k0 {
			t.Errorf("%s: different input, same key", name)
		}
	}
	if _, err := NewKey(KeyInput{Source: src, SQL: "select 1"}); !errors.Is(err, ErrUncacheable) {
		t.Errorf("empty policy context: %v, want ErrUncacheable", err)
	}
	if _, err := NewKey(KeyInput{Source: src, Policy: "p", SQL: "select 1", Args: []any{struct{}{}}}); !errors.Is(err, ErrUncacheable) {
		t.Errorf("unsupported argument: %v, want ErrUncacheable", err)
	}
}

func TestMemoryTier(t *testing.T) {
	mem := memory.NewCheckedAllocator(memory.NewGoAllocator())
	defer mem.AssertSize(t, 0)
	clk := &clock{t: time.Unix(1_000_000, 0)}
	c, err := New(Options{MemoryBytes: 1 << 20, TTL: time.Minute, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	src := uuid.New()
	ka, kb := key(t, src, "user:a", "select n"), key(t, src, "user:b", "select n")
	c.Put(ctx, ka, entry(t, mem, clk.t, time.Minute, 1, 2, 3))

	if _, ok := c.Get(ctx, kb); ok {
		t.Fatal("another policy context got the entry")
	}
	e, ok := c.Get(ctx, ka)
	if !ok || len(values(e)) != 3 || !e.Truncated || e.Rows != 3 {
		t.Fatalf("get: %v %+v", ok, e)
	}
	e.Release()

	clk.t = clk.t.Add(time.Minute)
	if _, ok := c.Get(ctx, ka); ok {
		t.Fatal("expired entry served")
	}
	if s := c.Stats(); s.MemoryEntries != 0 || s.MemoryBytes != 0 || s.Hits != 1 || s.Misses != 2 {
		t.Fatalf("stats: %+v", s)
	}

	// Eviction keeps the tier within its byte limit, least recently used first.
	one := entry(t, mem, clk.t, time.Minute, 1, 1)
	size := util.TotalRecordSize(one.Batches[0])
	one.Release()
	small, err := New(Options{MemoryBytes: size*2 + size/2, TTL: time.Minute, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}
	k1, k2, k3 := key(t, src, "p", "1"), key(t, src, "p", "2"), key(t, src, "p", "3")
	small.Put(ctx, k1, entry(t, mem, clk.t, time.Minute, 1, 1))
	small.Put(ctx, k2, entry(t, mem, clk.t, time.Minute, 2, 2))
	if e, ok := small.Get(ctx, k1); ok { // k1 is now the most recent
		e.Release()
	}
	small.Put(ctx, k3, entry(t, mem, clk.t, time.Minute, 3, 3))
	if _, ok := small.Get(ctx, k2); ok {
		t.Error("least recently used entry was not evicted")
	}
	for _, k := range []Key{k1, k3} {
		e, ok := small.Get(ctx, k)
		if !ok {
			t.Fatal("recent entry evicted")
		}
		e.Release()
	}
	small.InvalidateSource(ctx, src)
	if s := small.Stats(); s.MemoryEntries != 0 {
		t.Fatalf("after invalidate: %+v", s)
	}
	c.Purge(ctx)
}

func TestOversizedResultsAreNotKept(t *testing.T) {
	mem := memory.NewCheckedAllocator(memory.NewGoAllocator())
	defer mem.AssertSize(t, 0)
	c, err := New(Options{MemoryBytes: 1 << 20, MaxEntryBytes: 8, TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	k := key(t, uuid.New(), "p", "q")
	c.Put(context.Background(), k, entry(t, mem, time.Now(), time.Minute, 1, 2, 3, 4))
	if _, ok := c.Get(context.Background(), k); ok {
		t.Fatal("oversized result cached")
	}
}

func TestDiskTier(t *testing.T) {
	mem := memory.NewCheckedAllocator(memory.NewGoAllocator())
	defer mem.AssertSize(t, 0)
	dir := t.TempDir()
	clk := &clock{t: time.Unix(1_000_000, 0)}
	ctx := context.Background()
	opts := Options{Dir: dir, DiskBytes: 1 << 20, TTL: time.Minute, Now: clk.now}
	c, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	src := uuid.New()
	k := key(t, src, "user:a", "select n")
	c.Put(ctx, k, entry(t, mem, clk.t, time.Minute, 4, 5, 6))

	path := filepath.Join(dir, src.String(), k.String()+".parquet")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v, want 0600", info.Mode().Perm())
	}

	// A new process (empty memory) reads the entry back from disk.
	c2, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := c2.Get(ctx, k)
	if !ok {
		t.Fatal("disk entry not found after restart")
	}
	if got := values(e); len(got) != 3 || got[2] != 6 || !e.Truncated || e.Rows != 3 ||
		!e.CreatedAt.Equal(clk.t) || !e.ExpiresAt.Equal(clk.t.Add(time.Minute)) {
		t.Fatalf("round trip: %v %+v", got, e)
	}
	if v, ok := e.Schema.Metadata().GetValue("source"); !ok || v != "test" || e.Schema.Metadata().Len() != 1 {
		t.Errorf("schema metadata: %v", e.Schema.Metadata())
	}
	if v, ok := e.Schema.Field(0).Metadata.GetValue("kpivia.type"); !ok || v != "integer" || e.Schema.Field(0).Metadata.Len() != 1 {
		t.Errorf("field metadata lost: %v", e.Schema.Field(0).Metadata)
	}
	e.Release()
	if _, ok := c2.Get(ctx, key(t, src, "user:b", "select n")); ok {
		t.Fatal("another policy context got the disk entry")
	}

	// Expired files are swept, also after a restart.
	clk.t = clk.t.Add(2 * time.Minute)
	c3, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if s := c3.Stats(); s.DiskEntries != 0 {
		t.Fatalf("expired file kept: %+v", s)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expired file still on disk: %v", err)
	}

	// Invalidation removes the source's directory; purge leaves foreign files.
	c3.Put(ctx, k, entry(t, mem, clk.t, time.Minute, 1))
	c3.InvalidateSource(ctx, src)
	if _, err := os.Stat(filepath.Join(dir, src.String())); !os.IsNotExist(err) {
		t.Fatalf("source directory kept: %v", err)
	}
	foreign := filepath.Join(dir, "README")
	if err := os.WriteFile(foreign, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c3.Put(ctx, k, entry(t, mem, clk.t, time.Minute, 1))
	c3.Purge(ctx)
	if s := c3.Stats(); s.DiskEntries != 0 || s.DiskBytes != 0 || s.MemoryEntries != 0 {
		t.Fatalf("after purge: %+v", s)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("purge removed a file it did not create: %v", err)
	}
}

func TestDiskLimitEvictsEarliestExpiry(t *testing.T) {
	mem := memory.NewCheckedAllocator(memory.NewGoAllocator())
	defer mem.AssertSize(t, 0)
	dir := t.TempDir()
	clk := &clock{t: time.Unix(1_000_000, 0)}
	ctx := context.Background()
	probe, err := New(Options{Dir: t.TempDir(), TTL: time.Minute, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}
	probe.Put(ctx, key(t, uuid.New(), "p", "q"), entry(t, mem, clk.t, time.Minute, 1))
	_, fileSize := probe.Stats().DiskEntries, probe.Stats().DiskBytes

	c, err := New(Options{Dir: dir, DiskBytes: fileSize*2 + fileSize/2, TTL: time.Hour, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}
	src := uuid.New()
	k1, k2, k3 := key(t, src, "p", "1"), key(t, src, "p", "2"), key(t, src, "p", "3")
	c.Put(ctx, k1, entry(t, mem, clk.t, 3*time.Minute, 1))
	c.Put(ctx, k2, entry(t, mem, clk.t, time.Minute, 1)) // expires first
	c.Put(ctx, k3, entry(t, mem, clk.t, 2*time.Minute, 1))
	if s := c.Stats(); s.DiskEntries != 2 || s.DiskBytes > fileSize*2+fileSize/2 {
		t.Fatalf("stats: %+v (file %d)", s, fileSize)
	}
	if _, err := os.Stat(filepath.Join(dir, src.String(), k2.String()+".parquet")); !os.IsNotExist(err) {
		t.Fatal("entry closest to expiry was not evicted")
	}
}

func TestDisabled(t *testing.T) {
	c, err := New(Options{TTL: 0, MemoryBytes: 1 << 20})
	if err != nil || c != nil {
		t.Fatalf("zero TTL: %v %v", c, err)
	}
	mem := memory.NewCheckedAllocator(memory.NewGoAllocator())
	defer mem.AssertSize(t, 0)
	k := key(t, uuid.New(), "p", "q")
	c.Put(context.Background(), k, entry(t, mem, time.Now(), time.Minute, 1)) // releases
	if _, ok := c.Get(context.Background(), k); ok {
		t.Fatal("nil cache returned an entry")
	}
	c.InvalidateSource(context.Background(), uuid.New())
	c.Purge(context.Background())
	_ = c.Stats()
}

func TestDiskTierKeepsTypes(t *testing.T) {
	mem := memory.NewCheckedAllocator(memory.NewGoAllocator())
	defer mem.AssertSize(t, 0)
	ctx := context.Background()
	now := time.Now()
	c, err := New(Options{Dir: t.TempDir(), TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	schema := arrow.NewSchema([]arrow.Field{
		{Name: "ts", Type: &arrow.TimestampType{Unit: arrow.Microsecond, TimeZone: "UTC"}, Nullable: true},
		{Name: "local", Type: &arrow.TimestampType{Unit: arrow.Microsecond}, Nullable: true},
		{Name: "d", Type: arrow.FixedWidthTypes.Date32, Nullable: true},
		{Name: "t", Type: arrow.FixedWidthTypes.Time64us, Nullable: true},
		{Name: "dec", Type: &arrow.Decimal128Type{Precision: 18, Scale: 4}, Nullable: true},
		{Name: "s", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "b", Type: arrow.BinaryTypes.Binary, Nullable: true},
		{Name: "f", Type: arrow.PrimitiveTypes.Float64, Nullable: true},
		{Name: "ok", Type: arrow.FixedWidthTypes.Boolean, Nullable: true},
	}, nil)
	rb := array.NewRecordBuilder(mem, schema)
	defer rb.Release()
	rb.Field(0).(*array.TimestampBuilder).AppendValues([]arrow.Timestamp{1, 0}, []bool{true, false})
	rb.Field(1).(*array.TimestampBuilder).AppendValues([]arrow.Timestamp{2, 3}, nil)
	rb.Field(2).(*array.Date32Builder).AppendValues([]arrow.Date32{19000, 0}, []bool{true, false})
	rb.Field(3).(*array.Time64Builder).AppendValues([]arrow.Time64{5, 6}, nil)
	rb.Field(4).(*array.Decimal128Builder).AppendNull()
	rb.Field(4).(*array.Decimal128Builder).Append(decimal128.FromI64(12345))
	rb.Field(5).(*array.StringBuilder).AppendValues([]string{"å", ""}, []bool{true, false})
	rb.Field(6).(*array.BinaryBuilder).AppendValues([][]byte{{0, 1}, nil}, []bool{true, false})
	rb.Field(7).(*array.Float64Builder).AppendValues([]float64{1.5, 0}, []bool{true, false})
	rb.Field(8).(*array.BooleanBuilder).AppendValues([]bool{true, false}, nil)
	want := rb.NewRecordBatch()
	defer want.Release()
	want.Retain()
	k := key(t, uuid.New(), "p", "q")
	c.Put(ctx, k, &Entry{Schema: schema, Batches: []arrow.RecordBatch{want}, Rows: 2, CreatedAt: now, ExpiresAt: now.Add(time.Minute)})
	c.mu.Lock()
	for c.lru.Len() > 0 { // force the disk read
		c.removeLocked(c.lru.Back())
	}
	c.mu.Unlock()
	e, ok := c.Get(ctx, k)
	if !ok {
		t.Fatal("not found")
	}
	defer e.Release()
	if !e.Schema.Equal(schema) {
		t.Fatalf("schema:\n%v\nwant\n%v", e.Schema, schema)
	}
	if len(e.Batches) != 1 || !array.RecordEqual(e.Batches[0], want) {
		t.Fatalf("data:\n%v\nwant\n%v", e.Batches, want)
	}
}
