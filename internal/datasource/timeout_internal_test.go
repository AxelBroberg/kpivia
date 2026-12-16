// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMapTimeout(t *testing.T) {
	ioErr := errors.New("read tcp: i/o timeout")
	// A deadline that has passed counts even before ctx.Err reports it.
	past, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Millisecond))
	defer cancel()
	if err := mapTimeout(past, ioErr); !errors.Is(err, ErrTimeout) || !errors.Is(err, ioErr) {
		t.Fatalf("past deadline: %v", err)
	}
	future, cancel2 := context.WithTimeout(context.Background(), time.Hour)
	defer cancel2()
	if err := mapTimeout(future, ioErr); errors.Is(err, ErrTimeout) {
		t.Fatalf("future deadline mapped: %v", err)
	}
	if err := mapTimeout(context.Background(), ioErr); errors.Is(err, ErrTimeout) {
		t.Fatalf("no deadline mapped: %v", err)
	}
	if mapTimeout(past, nil) != nil {
		t.Fatal("nil error mapped")
	}
}
