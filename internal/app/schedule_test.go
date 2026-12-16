// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestIntegrationSubscriptionsAPI(t *testing.T) {
	db := pgtest.New(t)
	ring, err := crypto.ParseKeyring("k1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(config.Default(), slog.New(slog.DiscardHandler), WithDatabase(db.Pool), WithCrypto(crypto.NewService(ring)), WithSubjectFunc(testSubject))
	if err != nil {
		t.Fatal(err)
	}
	c := adminClient{t, testSubjects(a.Handler())}
	ctx := t.Context()
	alice, bob, viewer, admin := db.NewUser(t), db.NewUser(t), db.NewUser(t), db.NewUser(t)
	for u, role := range map[uuid.UUID]string{alice: authz.RoleAnalyst, bob: authz.RoleAnalyst, viewer: authz.RoleViewer, admin: authz.RoleAdmin} {
		if err := a.AuthzService.AssignRole(ctx, role, authz.UserPrincipal(u)); err != nil {
			t.Fatal(err)
		}
	}
	code, body := c.do(alice, http.MethodPost, "/api/v1/collections", `{"name":"Reports"}`)
	if code != http.StatusCreated {
		t.Fatalf("collection = %d %v", code, body)
	}
	col := body["id"].(string)
	code, body = c.do(alice, http.MethodPost, "/api/v1/questions", fmt.Sprintf(
		`{"name":"Revenue","collectionId":%q,"definition":{"kind":"sql","dataSourceId":%q,"sql":"select 1"}}`, col, uuid.NewString()))
	if code != http.StatusCreated {
		t.Fatalf("question = %d %v", code, body)
	}
	q := body["id"].(string)
	sub := fmt.Sprintf(`{"name":"Weekly","targetId":%q,"cron":"0 8 * * 1","timezone":"Europe/Stockholm","format":"csv","recipients":[{"kind":"user","userId":%q}]}`, q, alice)

	// Deny by default.
	if code, _ := c.do(uuid.Nil, http.MethodGet, "/api/v1/subscriptions", ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous list = %d", code)
	}
	if code, _ := c.do(viewer, http.MethodPost, "/api/v1/subscriptions", sub); code != http.StatusForbidden {
		t.Errorf("viewer create = %d", code)
	}
	if code, _ := c.do(alice, http.MethodPost, "/api/v1/delivery-channels", `{"name":"x","kind":"slack","url":"https://hooks.slack.test/x"}`); code != http.StatusForbidden {
		t.Errorf("analyst create channel = %d", code)
	}
	if code, _ := c.do(bob, http.MethodPost, "/api/v1/subscriptions", sub); code != http.StatusUnprocessableEntity {
		t.Errorf("bob subscribes to a question he cannot see = %d", code)
	}

	code, body = c.do(alice, http.MethodPost, "/api/v1/subscriptions", sub)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, body)
	}
	id := body["id"].(string)
	if body["nextRunAt"] == nil {
		t.Errorf("no next run: %v", body)
	}
	if code, _ := c.do(bob, http.MethodGet, "/api/v1/subscriptions/"+id, ""); code != http.StatusNotFound {
		t.Errorf("bob get = %d", code)
	}
	if code, _ := c.do(bob, http.MethodDelete, "/api/v1/subscriptions/"+id, ""); code != http.StatusNotFound {
		t.Errorf("bob delete = %d", code)
	}
	if code, _ := c.do(admin, http.MethodGet, "/api/v1/subscriptions/"+id, ""); code != http.StatusOK {
		t.Errorf("admin get = %d", code)
	}
	if code, _ := c.do(alice, http.MethodPut, "/api/v1/subscriptions/"+id, sub[:len(sub)-1]+`,"sendAsOwner":true}`); code != http.StatusUnprocessableEntity && code != http.StatusForbidden {
		t.Errorf("send-as-owner by analyst = %d", code)
	}

	// Channels: the admin creates one; secrets never come back.
	code, body = c.do(admin, http.MethodPost, "/api/v1/delivery-channels", `{"name":"Ops","kind":"webhook","url":"https://example.org/hook","secret":"topsecret"}`)
	if code != http.StatusCreated {
		t.Fatalf("channel = %d %v", code, body)
	}
	if _, leaked := body["url"]; leaked {
		t.Error("channel response contains the URL")
	}
	if code, body := c.do(alice, http.MethodGet, "/api/v1/delivery-channels", ""); code != http.StatusOK || len(body["items"].([]any)) != 1 {
		t.Errorf("list channels = %d %v", code, body)
	}
	if code, _ := c.do(alice, http.MethodPost, "/api/v1/delivery-channels", `{"name":"y","kind":"slack","url":"http://x"}`); code != http.StatusForbidden {
		t.Errorf("analyst channel create = %d", code)
	}
	if code, _ := c.do(admin, http.MethodPost, "/api/v1/delivery-channels", `{"name":"y","kind":"slack","url":"http://x"}`); code != http.StatusUnprocessableEntity {
		t.Errorf("insecure channel url = %d", code)
	}
	if code, _ := c.do(alice, http.MethodDelete, "/api/v1/subscriptions/"+id, ""); code != http.StatusNoContent {
		t.Errorf("delete = %d", code)
	}

	// Alerts: same ownership and permission rules.
	al := fmt.Sprintf(`{"name":"Low","targetId":%q,"condition":{"kind":"threshold","column":"n","op":"lt","value":10},"cron":"*/15 * * * *","timezone":"UTC","recipients":[{"kind":"user","userId":%q}]}`, q, alice)
	if code, _ := c.do(uuid.Nil, http.MethodGet, "/api/v1/alerts", ""); code != http.StatusUnauthorized {
		t.Errorf("anonymous alerts = %d", code)
	}
	if code, _ := c.do(viewer, http.MethodPost, "/api/v1/alerts", al); code != http.StatusForbidden {
		t.Errorf("viewer create alert = %d", code)
	}
	code, body = c.do(alice, http.MethodPost, "/api/v1/alerts", al)
	if code != http.StatusCreated {
		t.Fatalf("create alert = %d %v", code, body)
	}
	aid := body["id"].(string)
	if code, _ := c.do(alice, http.MethodPost, "/api/v1/alerts", `{"name":"x","targetId":"`+q+`","condition":{"kind":"threshold","column":"n"},"cron":"*/15 * * * *","timezone":"UTC","recipients":[{"kind":"user","userId":"`+alice.String()+`"}]}`); code != http.StatusUnprocessableEntity {
		t.Errorf("invalid condition = %d", code)
	}
	for _, m := range []string{http.MethodGet, http.MethodDelete} {
		if code, _ := c.do(bob, m, "/api/v1/alerts/"+aid, ""); code != http.StatusNotFound {
			t.Errorf("bob %s alert = %d", m, code)
		}
	}
	if code, _ := c.do(bob, http.MethodPut, "/api/v1/alerts/"+aid+"/snooze", `{"until":null}`); code != http.StatusNotFound {
		t.Errorf("bob snooze = %d", code)
	}
	if code, _ := c.do(alice, http.MethodPut, "/api/v1/alerts/"+aid+"/snooze", `{"until":"2000-01-01T00:00:00Z"}`); code != http.StatusUnprocessableEntity {
		t.Errorf("snooze in the past = %d", code)
	}
	if code, _ := c.do(alice, http.MethodPut, "/api/v1/alerts/"+aid+"/snooze", `{"until":null}`); code != http.StatusOK {
		t.Errorf("unsnooze = %d", code)
	}
	if code, body := c.do(alice, http.MethodGet, "/api/v1/alerts/"+aid+"/history", ""); code != http.StatusOK || len(body["items"].([]any)) != 0 {
		t.Errorf("history = %d %v", code, body)
	}
	if code, _ := c.do(alice, http.MethodDelete, "/api/v1/alerts/"+aid, ""); code != http.StatusNoContent {
		t.Errorf("delete alert = %d", code)
	}

	// Refresh jobs are admin-only.
	rj := fmt.Sprintf(`{"name":"Warm","kind":"cache_warm","targetId":%q,"cron":"*/30 * * * *","timezone":"UTC","warmUserIds":[%q]}`, q, alice)
	if code, _ := c.do(alice, http.MethodGet, "/api/v1/refresh-jobs", ""); code != http.StatusForbidden {
		t.Errorf("analyst list refresh jobs = %d", code)
	}
	if code, _ := c.do(alice, http.MethodPost, "/api/v1/refresh-jobs", rj); code != http.StatusForbidden {
		t.Errorf("analyst create refresh job = %d", code)
	}
	code, body = c.do(admin, http.MethodPost, "/api/v1/refresh-jobs", rj)
	if code != http.StatusCreated {
		t.Fatalf("admin create refresh job = %d %v", code, body)
	}
	if code, _ := c.do(admin, http.MethodDelete, "/api/v1/refresh-jobs/"+body["id"].(string), ""); code != http.StatusNoContent {
		t.Errorf("admin delete refresh job = %d", code)
	}
}
