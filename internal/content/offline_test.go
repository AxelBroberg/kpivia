// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
)

func TestIntegrationOfflineSettings(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	_, bob := e.user(t, authz.RoleAnalyst)

	d, err := e.svc.CreateItem(alice, content.KindDashboard, nil, content.ItemInput{
		Name:       "Sales",
		Definition: []byte(`{"schemaVersion":1,"tabs":[{"id":"t","name":"T"}],"cards":[]}`),
	})
	mustNoErr(t, err)

	// Off by default.
	got, err := e.svc.OfflineSettings(alice, d.ID)
	mustNoErr(t, err)
	if got.Enabled || got.AllowRestricted {
		t.Fatalf("default = %+v, want off", got)
	}

	// Allowing restricted data without enabling is invalid.
	if err := e.svc.SetOfflineSettings(alice, d.ID, content.OfflineSettings{AllowRestricted: true}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("allowRestricted without enabled: got %v, want ErrInvalid", err)
	}

	mustNoErr(t, e.svc.SetOfflineSettings(alice, d.ID, content.OfflineSettings{Enabled: true}))
	got, err = e.svc.OfflineSettings(alice, d.ID)
	mustNoErr(t, err)
	if !got.Enabled || got.AllowRestricted {
		t.Fatalf("after enable = %+v", got)
	}
	if !e.rec.has("dashboard.offline.update") {
		t.Error("the change was not audited")
	}

	// Someone who cannot see the dashboard learns nothing about it.
	if _, err := e.svc.OfflineSettings(bob, d.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("bob: got %v, want ErrNotFound", err)
	}
}
