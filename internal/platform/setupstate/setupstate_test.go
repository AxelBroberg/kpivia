// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package setupstate_test

import (
	"testing"

	"github.com/AxelBroberg/kpivia/internal/platform/setupstate"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func TestLoadEmptyInstall(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	s, err := setupstate.Load(t.Context(), db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	if s.DataSource || s.Dashboard {
		t.Fatalf("a new installation has nothing set up: %+v", s)
	}
}
