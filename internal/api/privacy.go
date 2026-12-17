// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/privacy"
)

func (s *Server) privacy() (*privacy.Service, error) {
	if s.deps.Privacy == nil {
		return nil, errUnavailable
	}
	return s.deps.Privacy, nil
}

// privacyError maps privacy errors onto problem responses.
func privacyError(err error) error {
	switch {
	case errors.Is(err, privacy.ErrNotFound):
		return errNotFound
	case errors.Is(err, privacy.ErrSelf), errors.Is(err, privacy.ErrLastAdmin):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, privacy.ErrConfirmation):
		return clientError(http.StatusBadRequest, "The email address does not match the account.")
	}
	return err
}

// GetPrivacyInventory implements gen.StrictServerInterface.
func (s *Server) GetPrivacyInventory(ctx context.Context, _ gen.GetPrivacyInventoryRequestObject) (gen.GetPrivacyInventoryResponseObject, error) {
	svc, err := s.privacy()
	if err != nil {
		return nil, err
	}
	inv, err := svc.Inventory(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.PrivacyInventory{Categories: make([]gen.PrivacyCategory, 0, len(inv)), Retention: []gen.PrivacyRetention{}}
	for _, c := range inv {
		out.Categories = append(out.Categories, gen.PrivacyCategory{
			Key: c.Key, Name: c.Name, Subjects: c.Subjects, Fields: c.Fields, Where: c.Where, Purpose: c.Purpose,
			LegalBasis: c.LegalBasis, Retention: c.Retention, Export: c.Export, Erasure: c.Erasure, Records: c.Records,
		})
	}
	for _, r := range svc.Retention() {
		out.Retention = append(out.Retention, gen.PrivacyRetention{Name: r.Name, Value: r.Value, Setting: r.Setting})
	}
	return gen.GetPrivacyInventory200JSONResponse(out), nil
}

// GetPrivacyTemplate implements gen.StrictServerInterface.
func (s *Server) GetPrivacyTemplate(_ context.Context, req gen.GetPrivacyTemplateRequestObject) (gen.GetPrivacyTemplateResponseObject, error) {
	svc, err := s.privacy()
	if err != nil {
		return nil, err
	}
	doc, err := svc.Template(string(req.Template))
	if err != nil {
		return nil, errNotFound
	}
	return gen.GetPrivacyTemplate200TextmarkdownResponse{Body: bytes.NewReader([]byte(doc)), ContentLength: int64(len(doc))}, nil
}

func (s *Server) exportPerson(ctx context.Context, id openapi_types.UUID) (map[string]any, string, error) {
	svc, err := s.privacy()
	if err != nil {
		return nil, "", err
	}
	exp, err := svc.Export(ctx, id)
	if err != nil {
		return nil, "", privacyError(err)
	}
	// Convert through JSON: the document is open-ended on purpose.
	raw, err := json.Marshal(exp)
	if err != nil {
		return nil, "", err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, "", err
	}
	return doc, fmt.Sprintf(`attachment; filename="personal-data-%s.json"`, id), nil
}

// ExportUserData implements gen.StrictServerInterface.
func (s *Server) ExportUserData(ctx context.Context, req gen.ExportUserDataRequestObject) (gen.ExportUserDataResponseObject, error) {
	doc, disposition, err := s.exportPerson(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	noStore := "no-store"
	return gen.ExportUserData200JSONResponse{Body: doc, Headers: gen.ExportUserData200ResponseHeaders{ContentDisposition: &disposition, CacheControl: &noStore}}, nil
}

// ExportOwnData implements gen.StrictServerInterface.
func (s *Server) ExportOwnData(ctx context.Context, _ gen.ExportOwnDataRequestObject) (gen.ExportOwnDataResponseObject, error) {
	u, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	doc, disposition, err := s.exportPerson(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	noStore := "no-store"
	return gen.ExportOwnData200JSONResponse{Body: doc, Headers: gen.ExportOwnData200ResponseHeaders{ContentDisposition: &disposition, CacheControl: &noStore}}, nil
}

// EraseUser implements gen.StrictServerInterface.
func (s *Server) EraseUser(ctx context.Context, req gen.EraseUserRequestObject) (gen.EraseUserResponseObject, error) {
	svc, err := s.privacy()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	a, err := s.authSvc()
	if err != nil {
		return nil, err
	}
	// Erasure cannot be undone: ask for a fresh password confirmation, and
	// refuse to touch someone with permissions the caller lacks.
	if err := a.RequireRecentAuth(ctx); err != nil {
		return nil, err
	}
	if err := s.requireCovers(ctx, req.UserId); err != nil {
		return nil, err
	}
	res, err := svc.Erase(ctx, req.UserId, req.Body.ConfirmEmail)
	if err != nil {
		return nil, privacyError(err)
	}
	return gen.EraseUser200JSONResponse{
		AuditEventsPseudonymised: res.AuditEventsPseudonymised, QueriesDeleted: res.QueriesDeleted, RecipientsDeleted: res.RecipientsDeleted,
	}, nil
}
