// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/sharing"
)

// publicLinkScopes are the permissions a public link's viewer acts with: the
// creator's access, narrowed to reading content (ADR-0032).
var publicLinkScopes = []string{string(authz.ContentRead)}

func (s *Server) sharing() (*sharing.Service, error) {
	if s.deps.Sharing == nil {
		return nil, errUnavailable
	}
	return s.deps.Sharing, nil
}

func toAPIPublicLink(l sharing.Link) gen.PublicLink {
	return gen.PublicLink{
		Id: l.ID, Prefix: l.Prefix, HasPassword: l.HasPassword, CreatedBy: l.CreatedBy, CreatedAt: l.CreatedAt,
		ExpiresAt: l.ExpiresAt, RevokedAt: l.RevokedAt, UseCount: l.UseCount, LastUsedAt: l.LastUsedAt,
	}
}

func sharingError(err error) error {
	switch {
	case errors.Is(err, sharing.ErrNotFound):
		return errNotFound
	case errors.Is(err, sharing.ErrDisabled):
		return clientError(http.StatusConflict, "Public links are turned off on this server.")
	case errors.Is(err, sharing.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, sharing.ErrWrongPassword):
		return clientError(http.StatusUnauthorized, "The password is not correct.")
	case errors.Is(err, sharing.ErrLocked):
		return clientError(http.StatusTooManyRequests, "Too many wrong passwords. Try again in a few minutes.")
	}
	return err
}

// requireDashboardManage checks that the caller manages the dashboard.
func (s *Server) requireDashboardManage(ctx context.Context, id uuid.UUID) error {
	svc, err := s.content()
	if err != nil {
		return err
	}
	if err := svc.RequireItem(ctx, authz.LevelManage, content.KindDashboard, id); err != nil {
		return contentError(err)
	}
	return nil
}

func actorOfCaller(ctx context.Context) audit.Actor {
	if u, ok := auth.CurrentUser(ctx); ok {
		return audit.Actor{Type: audit.ActorUser, ID: u.ID.String(), Name: u.Email}
	}
	return audit.Actor{Type: audit.ActorAnonymous}
}

// ListPublicLinks implements gen.StrictServerInterface.
func (s *Server) ListPublicLinks(ctx context.Context, req gen.ListPublicLinksRequestObject) (gen.ListPublicLinksResponseObject, error) {
	sh, err := s.sharing()
	if err != nil {
		return nil, err
	}
	if err := s.requireDashboardManage(ctx, req.DashboardId); err != nil {
		return nil, err
	}
	links, err := sh.List(ctx, req.DashboardId)
	if err != nil {
		return nil, err
	}
	out := gen.ListPublicLinks200JSONResponse{
		Enabled: sh.Config().Enabled, MaxLifetimeHours: int(sh.Config().MaxLifetime / time.Hour),
		Links: make([]gen.PublicLink, len(links)),
	}
	for i, l := range links {
		out.Links[i] = toAPIPublicLink(l)
	}
	return out, nil
}

// CreatePublicLink implements gen.StrictServerInterface.
func (s *Server) CreatePublicLink(ctx context.Context, req gen.CreatePublicLinkRequestObject) (gen.CreatePublicLinkResponseObject, error) {
	sh, err := s.sharing()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	if err := s.requireDashboardManage(ctx, req.DashboardId); err != nil {
		return nil, err
	}
	me, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, authz.ErrUnauthenticated
	}
	link, secret, err := sh.Create(ctx, actorOfCaller(ctx), req.DashboardId, me.ID, req.Body.ExpiresAt, deref(req.Body.Password))
	if err != nil {
		return nil, sharingError(err)
	}
	return gen.CreatePublicLink201JSONResponse{Link: toAPIPublicLink(link), Secret: secret}, nil
}

// RevokePublicLink implements gen.StrictServerInterface.
func (s *Server) RevokePublicLink(ctx context.Context, req gen.RevokePublicLinkRequestObject) (gen.RevokePublicLinkResponseObject, error) {
	sh, err := s.sharing()
	if err != nil {
		return nil, err
	}
	if err := s.requireDashboardManage(ctx, req.DashboardId); err != nil {
		return nil, err
	}
	if err := sh.Revoke(ctx, actorOfCaller(ctx), req.DashboardId, req.LinkId); err != nil {
		return nil, sharingError(err)
	}
	return gen.RevokePublicLink204Response{}, nil
}

// openPublicLink resolves a link secret and returns a context in which the
// request acts as the link's creator, limited to reading content. Everything
// that is wrong with the link (unknown, expired, revoked, disabled, creator
// gone or disabled) is the same 404; a link that still needs its password is
// a 401.
func (s *Server) openPublicLink(ctx context.Context, secret, unlock string, needUnlocked bool) (*sharing.Resolved, context.Context, error) {
	sh, err := s.sharing()
	if err != nil {
		return nil, nil, err
	}
	if s.deps.Auth == nil {
		return nil, nil, errUnavailable
	}
	l, err := sh.Resolve(ctx, secret)
	if err != nil {
		return nil, nil, sharingError(err)
	}
	if needUnlocked && !sh.Unlocked(l, unlock) {
		return nil, nil, clientError(http.StatusUnauthorized, "This link needs its password.")
	}
	creator, err := s.deps.Auth.UserByID(ctx, l.CreatedBy)
	if err != nil || creator.Status != auth.StatusActive || creator.Kind != auth.KindUser {
		return nil, nil, errNotFound
	}
	p := &auth.Principal{
		User: creator, Method: auth.MethodAPIToken, AuthenticatedAt: time.Now(),
		Scopes: publicLinkScopes, Embed: true,
	}
	return l, auth.WithPrincipal(ctx, p), nil
}

// GetPublicDashboard implements gen.StrictServerInterface.
func (s *Server) GetPublicDashboard(ctx context.Context, req gen.GetPublicDashboardRequestObject) (gen.GetPublicDashboardResponseObject, error) {
	l, ctx, err := s.openPublicLink(ctx, req.Secret, deref(req.Params.XPublicLinkUnlock), false)
	if err != nil {
		return nil, err
	}
	sh, _ := s.sharing()
	if !sh.Unlocked(l, deref(req.Params.XPublicLinkUnlock)) {
		return gen.GetPublicDashboard200JSONResponse{RequiresPassword: true}, nil
	}
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindDashboard, l.DashboardID)
	if err != nil {
		// The creator lost access, or the dashboard is gone.
		return nil, errNotFound
	}
	var def gen.DashboardDefinition
	if err := json.Unmarshal(item.Definition, &def); err != nil {
		return nil, err
	}
	var stored storedDashboard
	_ = json.Unmarshal(item.Definition, &stored)
	cards := []gen.PublicDashboardCard{}
	for _, c := range stored.Cards {
		qid, perr := uuid.Parse(c.QuestionID)
		if c.Type != content.CardQuestion || perr != nil {
			continue
		}
		qi, err := svc.GetItem(ctx, content.KindQuestion, qid)
		if err != nil {
			continue
		}
		var q struct {
			Visualisation map[string]any `json:"visualisation"`
		}
		if json.Unmarshal(qi.Definition, &q) != nil {
			continue
		}
		cards = append(cards, gen.PublicDashboardCard{CardId: c.ID, Visualisation: &q.Visualisation})
	}
	_ = sh.Touch(context.WithoutCancel(ctx), l.ID)
	id := l.DashboardID
	exp := l.ExpiresAt
	name := item.Name
	return gen.GetPublicDashboard200JSONResponse{
		RequiresPassword: false, DashboardId: &id, Name: &name, Definition: &def, Cards: &cards, ExpiresAt: &exp,
	}, nil
}

// UnlockPublicLink implements gen.StrictServerInterface.
func (s *Server) UnlockPublicLink(ctx context.Context, req gen.UnlockPublicLinkRequestObject) (gen.UnlockPublicLinkResponseObject, error) {
	sh, err := s.sharing()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	tok, exp, err := sh.Unlock(ctx, req.Secret, req.Body.Password)
	if err != nil {
		return nil, sharingError(err)
	}
	return gen.UnlockPublicLink200JSONResponse{Token: tok, ExpiresAt: exp}, nil
}

// publicCardResult writes a public card's result as a QueryResult.
type publicCardResult struct{ dashboardResult }

func (r publicCardResult) VisitRunPublicDashboardCardResponse(w http.ResponseWriter) error {
	return r.VisitRunDashboardCardResponse(w)
}

// RunPublicDashboardCard implements gen.StrictServerInterface.
func (s *Server) RunPublicDashboardCard(ctx context.Context, req gen.RunPublicDashboardCardRequestObject) (gen.RunPublicDashboardCardResponseObject, error) {
	l, ctx, err := s.openPublicLink(ctx, req.Secret, deref(req.Params.XPublicLinkUnlock), true)
	if err != nil {
		return nil, err
	}
	res, err := s.RunDashboardCard(ctx, gen.RunDashboardCardRequestObject{
		DashboardId: l.DashboardID, CardId: req.CardId, Body: req.Body,
	})
	if err != nil {
		return nil, err
	}
	dr, ok := res.(dashboardResult)
	if !ok {
		return nil, errors.New("unexpected card result")
	}
	return publicCardResult{dr}, nil
}
