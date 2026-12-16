// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
)

func TestIntegrationListViewableDefinitionsRespectsPermissions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	bobID, bob := e.user(t, authz.RoleAnalyst)

	sales, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "Sales"})
	mustNoErr(t, err)
	emea, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "EMEA", ParentID: &sales.ID})
	mustNoErr(t, err)
	hr, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "HR"})
	mustNoErr(t, err)
	_, err = e.svc.CreateItem(alice, content.KindQuestion, &emea.ID, content.ItemInput{Name: "Revenue", Definition: question("select 1")})
	mustNoErr(t, err)
	_, err = e.svc.CreateItem(alice, content.KindQuestion, &hr.ID, content.ItemInput{Name: "Salaries", Definition: question("select 2")})
	mustNoErr(t, err)
	mine, err := e.svc.CreateItem(alice, content.KindQuestion, nil, content.ItemInput{Name: "Private", Definition: question("select 3")})
	mustNoErr(t, err)

	got, err := e.svc.ListViewableDefinitions(alice, content.KindQuestion, content.KindDashboard)
	mustNoErr(t, err)
	if len(got) != 3 {
		t.Errorf("alice sees %d items, want 3", len(got))
	}
	// Definitions come with the items.
	for _, it := range got {
		if len(it.Definition) == 0 {
			t.Errorf("%s has no definition", it.Name)
		}
	}

	got, err = e.svc.ListViewableDefinitions(bob, content.KindQuestion)
	mustNoErr(t, err)
	if len(got) != 0 {
		t.Errorf("bob sees %d items before any grant", len(got))
	}

	// A grant on a parent collection reaches the child's items only.
	mustNoErr(t, e.svc.SetCollectionAccess(alice, sales.ID, authz.UserPrincipal(bobID), authz.LevelView))
	got, err = e.svc.ListViewableDefinitions(bob, content.KindQuestion)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].Name != "Revenue" {
		t.Errorf("bob after collection grant: %v", got)
	}

	// A grant on the item alone is enough for that item.
	mustNoErr(t, e.svc.SetItemAccess(alice, content.KindQuestion, mine.ID, authz.UserPrincipal(bobID), authz.LevelView))
	got, err = e.svc.ListViewableDefinitions(bob, content.KindQuestion)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Errorf("bob after item grant: %v", got)
	}
	for _, it := range got {
		if it.Name == "Salaries" {
			t.Error("bob sees Salaries")
		}
	}
}
