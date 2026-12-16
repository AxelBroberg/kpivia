// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
)

func names(res []content.SearchResult) map[string]string {
	out := map[string]string{}
	for _, r := range res {
		out[r.Name] = r.Type
	}
	return out
}

func TestIntegrationSearchRespectsPermissions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	bobID, bob := e.user(t, authz.RoleAnalyst)
	_, admin := e.user(t, authz.RoleAdmin)

	sales, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "Sales reports"})
	mustNoErr(t, err)
	emea, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "EMEA", ParentID: &sales.ID})
	mustNoErr(t, err)
	_, err = e.svc.CreateItem(alice, content.KindQuestion, &emea.ID, content.ItemInput{Name: "Revenue by region", Description: "Quarterly figures", Definition: question("select 1")})
	mustNoErr(t, err)
	_, err = e.svc.CreateItem(alice, content.KindQuestion, nil, content.ItemInput{Name: "Revenue forecast (private)", Definition: question("select 2")})
	mustNoErr(t, err)
	hr, err := e.svc.CreateCollection(alice, content.CollectionInput{Name: "HR secrets"})
	mustNoErr(t, err)
	_, err = e.svc.CreateItem(alice, content.KindQuestion, &hr.ID, content.ItemInput{Name: "Salaries", Definition: question("select 3")})
	mustNoErr(t, err)

	// Alice sees what she made, by prefix, by fuzzy match and by description.
	for q, want := range map[string]string{
		"reven":            "Revenue by region",
		"revenue region":   "Revenue by region",
		"reveune":          "Revenue by region", // transposed letters
		"quarterly":        "Revenue by region",
		"sales":            "Sales reports",
		"Salaries":         "Salaries",
		"revenue forecast": "Revenue forecast (private)",
	} {
		res, err := e.svc.Search(alice, content.SearchParams{Query: q})
		mustNoErr(t, err)
		if _, ok := names(res)[want]; !ok {
			t.Errorf("alice search %q: got %v, want %q", q, names(res), want)
		}
	}

	// Bob sees nothing at all: no names, not even through fuzzy matching.
	for _, q := range []string{"revenue", "sales", "salaries", "emea", "hr", "secrets", ""} {
		res, err := e.svc.Search(bob, content.SearchParams{Query: q})
		mustNoErr(t, err)
		if len(res) != 0 {
			t.Errorf("bob search %q leaked %v", q, names(res))
		}
	}

	// Grant on the parent reaches the child collection and its question,
	// but not siblings, nor private root items of others.
	mustNoErr(t, e.svc.SetCollectionAccess(alice, sales.ID, authz.UserPrincipal(bobID), authz.LevelView))
	res, err := e.svc.Search(bob, content.SearchParams{Query: "revenue"})
	mustNoErr(t, err)
	got := names(res)
	if len(got) != 1 || got["Revenue by region"] != "question" {
		t.Errorf("bob after grant: %v", got)
	}
	res, err = e.svc.Search(bob, content.SearchParams{Types: []string{content.TypeCollection}})
	mustNoErr(t, err)
	if got := names(res); len(got) != 2 || got["EMEA"] != "collection" || got["Sales reports"] != "collection" {
		t.Errorf("bob collections: %v", got)
	}
	for _, r := range res {
		if r.Name == "EMEA" && r.CollectionName != "Sales reports" {
			t.Errorf("EMEA should carry its parent's name: %+v", r)
		}
	}
	if res, _ := e.svc.Search(bob, content.SearchParams{Query: "salaries"}); len(res) != 0 {
		t.Errorf("bob sees HR: %v", names(res))
	}

	// A grant on the item alone is enough for that item.
	private, err := e.svc.ListItems(alice, content.KindQuestion, nil)
	mustNoErr(t, err)
	mustNoErr(t, e.svc.SetItemAccess(alice, content.KindQuestion, private[0].ID, authz.UserPrincipal(bobID), authz.LevelView))
	res, err = e.svc.Search(bob, content.SearchParams{Query: "forecast"})
	mustNoErr(t, err)
	if len(res) != 1 {
		t.Errorf("bob direct item grant: %v", names(res))
	}

	// The name of a collection bob cannot see is not revealed: the private
	// question is visible only through its own grant.
	for _, r := range res {
		if r.Name == "Revenue forecast (private)" && (r.CollectionName != "" || r.CollectionID != nil) {
			t.Errorf("collection leaked through item hit: %+v", r)
		}
	}
	// Admins see everything; an empty query lists recent content.
	res, err = e.svc.Search(admin, content.SearchParams{})
	mustNoErr(t, err)
	if len(res) != 6 {
		t.Errorf("admin recent: %d results %v, want 6", len(res), names(res))
	}
	// Revoking removes the hits again.
	mustNoErr(t, e.svc.SetCollectionAccess(alice, sales.ID, authz.UserPrincipal(bobID), authz.LevelNone))
	// Only the directly shared question remains.
	res, err = e.svc.Search(bob, content.SearchParams{Query: "revenue"})
	mustNoErr(t, err)
	if got := names(res); len(got) != 1 || got["Revenue forecast (private)"] == "" {
		t.Errorf("bob after revoke: %v", got)
	}
}

func TestIntegrationSearchInput(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, alice := e.user(t, authz.RoleAnalyst)
	_, err := e.svc.CreateItem(alice, content.KindQuestion, nil, content.ItemInput{Name: "O'Brien & sons: Q4", Definition: question("select 1")})
	mustNoErr(t, err)
	// tsquery operators and quotes in user input must not break or alter the query.
	for _, q := range []string{"o'brien", "& | ! : *", "'", "a:*b", `"unterminated`, "(", "\\", "q4 & sons", "\x00"} {
		if _, err := e.svc.Search(alice, content.SearchParams{Query: q}); err != nil {
			t.Errorf("query %q: %v", q, err)
		}
	}
	res, err := e.svc.Search(alice, content.SearchParams{Query: "q4 sons"})
	mustNoErr(t, err)
	if len(res) != 1 {
		t.Errorf("got %v", names(res))
	}
	if _, err := e.svc.Search(alice, content.SearchParams{Types: []string{"widget"}}); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("unknown type: got %v", err)
	}
	long := make([]byte, 300)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := e.svc.Search(alice, content.SearchParams{Query: string(long)}); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("long query: got %v", err)
	}
}
