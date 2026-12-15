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
}
