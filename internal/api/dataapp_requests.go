// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/dataapp"
)

var errNoDataApp = clientError(http.StatusServiceUnavailable, "Data app requests need the metadata database.")

func (s *Server) dataApps() (*dataapp.Service, error) {
	if s.deps.DataApp == nil {
		return nil, errNoDataApp
	}
	return s.deps.DataApp, nil
}

// dataAppError maps errors of data app requests to client errors.
func dataAppError(err error) error {
	switch {
	case errors.Is(err, dataapp.ErrNotFound):
		return errNotFound
	case errors.Is(err, dataapp.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, dataapp.ErrConflict):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, dataapp.ErrUnavailable):
		return clientError(http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, dataapp.ErrForbidden):
		return clientError(http.StatusForbidden, "You are not allowed to do this.")
	}
	return err
}

func toAPIAppRequest(r dataapp.Request) gen.AppRequest {
	return gen.AppRequest{
		Id: r.ID, AppId: r.AppID, TableId: r.TableID, RowId: r.RowID, State: gen.AppRequestState(r.State),
		SubmittedBy: r.SubmittedBy, AssigneeId: r.AssigneeID, DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt,
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// ListAppRequests implements gen.StrictServerInterface.
func (s *Server) ListAppRequests(ctx context.Context, r gen.ListAppRequestsRequestObject) (gen.ListAppRequestsResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	state := ""
	if r.Params.State != nil {
		state = string(*r.Params.State)
	}
	list, err := svc.List(ctx, r.AppId, state, r.Params.After, deref(r.Params.Limit))
	if err != nil {
		return nil, dataAppError(err)
	}
	out := gen.ListAppRequests200JSONResponse{Items: make([]gen.AppRequest, len(list))}
	for i, q := range list {
		out.Items[i] = toAPIAppRequest(q)
	}
	return out, nil
}

// SubmitAppRequest implements gen.StrictServerInterface.
func (s *Server) SubmitAppRequest(ctx context.Context, r gen.SubmitAppRequestRequestObject) (gen.SubmitAppRequestResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	req, err := svc.Submit(ctx, r.AppId, r.Body.ActionId, r.Body.RowId, deref(r.Body.Comment))
	if err != nil {
		return nil, dataAppError(err)
	}
	return gen.SubmitAppRequest201JSONResponse(toAPIAppRequest(req)), nil
}

// ActOnAppRequest implements gen.StrictServerInterface.
func (s *Server) ActOnAppRequest(ctx context.Context, r gen.ActOnAppRequestRequestObject) (gen.ActOnAppRequestResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	var assignee *uuid.UUID
	if r.Body.Assignee != nil {
		a := *r.Body.Assignee
		assignee = &a
	}
	req, err := svc.Act(ctx, r.AppId, r.RequestId, dataapp.ActionInput{
		ActionID: r.Body.ActionId, Comment: deref(r.Body.Comment), Assignee: assignee,
	})
	if err != nil {
		return nil, dataAppError(err)
	}
	return gen.ActOnAppRequest200JSONResponse(toAPIAppRequest(req)), nil
}

// ListAppRequestEvents implements gen.StrictServerInterface.
func (s *Server) ListAppRequestEvents(ctx context.Context, r gen.ListAppRequestEventsRequestObject) (gen.ListAppRequestEventsResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	list, err := svc.Events(ctx, r.AppId, r.RequestId)
	if err != nil {
		return nil, dataAppError(err)
	}
	out := gen.ListAppRequestEvents200JSONResponse{Items: make([]gen.AppRequestEvent, len(list))}
	for i, e := range list {
		out.Items[i] = gen.AppRequestEvent{
			Seq: e.Seq, Action: gen.AppRequestEventAction(e.Action), ActorId: e.ActorID,
			Comment: e.Comment, AssigneeId: e.AssigneeID, At: e.At,
		}
	}
	return out, nil
}

// GetDataAppViewer implements gen.StrictServerInterface.
func (s *Server) GetDataAppViewer(ctx context.Context, r gen.GetDataAppViewerRequestObject) (gen.GetDataAppViewerResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	roles, err := svc.ViewerRoles(ctx, r.AppId)
	if err != nil {
		return nil, dataAppError(err)
	}
	return gen.GetDataAppViewer200JSONResponse{Roles: roles}, nil
}

// ListDataAppWebhooks implements gen.StrictServerInterface.
func (s *Server) ListDataAppWebhooks(ctx context.Context, r gen.ListDataAppWebhooksRequestObject) (gen.ListDataAppWebhooksResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	list, err := svc.Webhooks(ctx, r.AppId)
	if err != nil {
		return nil, dataAppError(err)
	}
	out := gen.ListDataAppWebhooks200JSONResponse{Items: make([]gen.DataAppWebhookStatus, len(list))}
	for i, h := range list {
		out.Items[i] = gen.DataAppWebhookStatus{Id: h.ID, Name: h.Name, Signed: h.Signed}
	}
	return out, nil
}

// RotateDataAppWebhookSecret implements gen.StrictServerInterface.
func (s *Server) RotateDataAppWebhookSecret(ctx context.Context, r gen.RotateDataAppWebhookSecretRequestObject) (gen.RotateDataAppWebhookSecretResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	secret, err := svc.RotateWebhookSecret(ctx, r.AppId, r.WebhookId)
	if err != nil {
		return nil, dataAppError(err)
	}
	return gen.RotateDataAppWebhookSecret200JSONResponse{Secret: secret}, nil
}

// ClearDataAppWebhookSecret implements gen.StrictServerInterface.
func (s *Server) ClearDataAppWebhookSecret(ctx context.Context, r gen.ClearDataAppWebhookSecretRequestObject) (gen.ClearDataAppWebhookSecretResponseObject, error) {
	svc, err := s.dataApps()
	if err != nil {
		return nil, err
	}
	if err := svc.ClearWebhookSecret(ctx, r.AppId, r.WebhookId); err != nil {
		return nil, dataAppError(err)
	}
	return gen.ClearDataAppWebhookSecret204Response{}, nil
}
