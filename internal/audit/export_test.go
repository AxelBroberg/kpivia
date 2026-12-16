// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

// memSink collects what it receives and can be made to fail.
type memSink struct {
	mu     sync.Mutex
	name   string
	got    []audit.Exported
	fail   error
	block  chan struct{}
	called chan struct{}
}

func (m *memSink) Name() string { return m.name }
func (m *memSink) Close() error { return nil }
func (m *memSink) Send(_ context.Context, evs []audit.Exported) error {
	if m.called != nil {
		m.called <- struct{}{}
	}
	if m.block != nil {
		<-m.block
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.got = append(m.got, evs...)
	return nil
}

func (m *memSink) seqs() []int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []int64
	for _, e := range m.got {
		out = append(out, e.Seq)
	}
	return out
}

func TestIntegrationExporter(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	record(t, audit.NewStore(db.Pool), 5)

	sink := &memSink{name: "test"}
	x := audit.NewExporter(db.Pool, slog.New(slog.DiscardHandler), audit.ExporterOptions{BatchSize: 3, Personal: true}, sink)
	ctx := t.Context()

	if n, err := x.ExportOnce(ctx, sink); err != nil || n != 3 {
		t.Fatalf("first batch: %d, %v", n, err)
	}
	// A failed batch is retried from the same cursor.
	sink.fail = errors.New("siem down")
	if _, err := x.ExportOnce(ctx, sink); err == nil {
		t.Fatal("failure not reported")
	}
	sink.fail = nil
	if n, err := x.ExportOnce(ctx, sink); err != nil || n != 2 {
		t.Fatalf("second batch: %d, %v", n, err)
	}
	if n, err := x.ExportOnce(ctx, sink); err != nil || n != 0 {
		t.Fatalf("caught up: %d, %v", n, err)
	}
	if got := sink.seqs(); len(got) != 5 || got[0] != 1 || got[4] != 5 {
		t.Fatalf("delivered %v", got)
	}
	e := sink.got[0]
	if e.Client == nil || e.Client.IP != "192.0.2.1" || e.Actor.Name != "ada@example.com" || len(e.Hash) != 64 {
		t.Errorf("exported event %+v", e)
	}

	// Another sink starts from the beginning, here without personal data.
	other := &memSink{name: "other"}
	xp := audit.NewExporter(db.Pool, slog.New(slog.DiscardHandler), audit.ExporterOptions{BatchSize: 10, Personal: false}, other)
	if n, err := xp.ExportOnce(ctx, other); err != nil || n != 5 {
		t.Fatalf("other sink: %d, %v", n, err)
	}
	if other.got[0].Client != nil || other.got[0].Actor.Name != "" {
		t.Errorf("personal data exported: %+v", other.got[0])
	}
}

func TestIntegrationExporterOneReplicaPerSink(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	record(t, audit.NewStore(db.Pool), 2)
	slow := &memSink{name: "shared", block: make(chan struct{}), called: make(chan struct{}, 1)}
	x := audit.NewExporter(db.Pool, slog.New(slog.DiscardHandler), audit.ExporterOptions{}, slow)

	done := make(chan error, 1)
	go func() { _, err := x.ExportOnce(t.Context(), slow); done <- err }()
	<-slow.called // the first exporter holds the cursor and is sending

	// A second replica skips the sink instead of sending the same batch.
	fast := &memSink{name: "shared"}
	if n, err := audit.NewExporter(db.Pool, slog.New(slog.DiscardHandler), audit.ExporterOptions{}, fast).ExportOnce(t.Context(), fast); err != nil || n != 0 {
		t.Errorf("concurrent export: %d, %v", n, err)
	}
	close(slow.block)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(slow.seqs()) != 2 || len(fast.seqs()) != 0 {
		t.Errorf("slow %v fast %v", slow.seqs(), fast.seqs())
	}
}

func TestIntegrationExporterRun(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	record(t, audit.NewStore(db.Pool), 3)
	sink := &memSink{name: "run", called: make(chan struct{}, 10)}
	x := audit.NewExporter(db.Pool, slog.New(slog.DiscardHandler), audit.ExporterOptions{}, sink)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- x.Run(ctx) }()
	<-sink.called
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(sink.seqs()) != 3 {
		t.Errorf("delivered %v", sink.seqs())
	}
}

func TestIntegrationWriteJSONL(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	record(t, audit.NewStore(db.Pool), 4)
	// Pseudonymised events export without personal data.
	if _, err := db.Pool.Exec(t.Context(), "DELETE FROM audit_event_personal WHERE seq = 2"); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	n, err := audit.WriteJSONL(t.Context(), db.Pool, &buf, 1, 3, true)
	if err != nil || n != 2 {
		t.Fatalf("WriteJSONL = %d, %v", n, err)
	}
	sc := bufio.NewScanner(&buf)
	var lines []audit.Exported
	for sc.Scan() {
		var e audit.Exported
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, e)
	}
	if len(lines) != 2 || lines[0].Seq != 2 || lines[1].Seq != 3 {
		t.Fatalf("lines %+v", lines)
	}
	if lines[0].Client != nil || lines[0].Actor.Name != "" || lines[1].Client == nil {
		t.Errorf("personal data: %+v / %+v", lines[0], lines[1])
	}
	if lines[1].PrevHash != lines[0].Hash {
		t.Error("exported chain does not link")
	}
}
