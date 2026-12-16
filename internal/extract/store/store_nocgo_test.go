// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !cgo

package store_test

import (
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/extract/store"
)

func TestNoCgoFailsClearly(t *testing.T) {
	_, err := store.New(store.Config{Dir: t.TempDir()}, nil, nil, audit.Nop{})
	if !errors.Is(err, store.ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
}
