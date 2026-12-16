// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/content"
)

func toAPIDocument(i content.Item) (gen.Document, error) {
	var def gen.DocumentDefinition
	if err := json.Unmarshal(i.Definition, &def); err != nil {
		return gen.Document{}, fmt.Errorf("stored document definition: %w", err)
	}
	return gen.Document{
		Id: i.ID, Kind: gen.DocumentKind(i.Kind), CollectionId: i.CollectionID, Name: i.Name, Description: i.Description,
		Version: i.Version, CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
		Definition: def,
	}, nil
}

func documentInput(name string, description *string, def gen.DocumentDefinition, comment *string) (content.ItemInput, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return content.ItemInput{}, fmt.Errorf("%w: definition", content.ErrInvalid)
	}
	return content.ItemInput{Name: name, Description: deref(description), Definition: raw, Comment: deref(comment)}, nil
}

// CreateDocument implements gen.StrictServerInterface.
func (s *Server) CreateDocument(ctx context.Context, req gen.CreateDocumentRequestObject) (gen.CreateDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := documentInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.CreateItem(ctx, content.KindDocument, req.Body.CollectionId, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.CreateDocument201JSONResponse(q), nil
}

// GetDocument implements gen.StrictServerInterface.
func (s *Server) GetDocument(ctx context.Context, req gen.GetDocumentRequestObject) (gen.GetDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	item, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.GetDocument200JSONResponse(q), nil
}

// UpdateDocument implements gen.StrictServerInterface.
func (s *Server) UpdateDocument(ctx context.Context, req gen.UpdateDocumentRequestObject) (gen.UpdateDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	in, err := documentInput(req.Body.Name, req.Body.Description, req.Body.Definition, req.Body.Comment)
	if err != nil {
		return nil, contentError(err)
	}
	item, err := svc.UpdateItem(ctx, content.KindDocument, req.DocumentId, req.Body.Version, in)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.UpdateDocument200JSONResponse(q), nil
}

// DeleteDocument implements gen.StrictServerInterface.
func (s *Server) DeleteDocument(ctx context.Context, req gen.DeleteDocumentRequestObject) (gen.DeleteDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteItem(ctx, content.KindDocument, req.DocumentId); err != nil {
		return nil, contentError(err)
	}
	return gen.DeleteDocument204Response{}, nil
}

// MoveDocument implements gen.StrictServerInterface.
func (s *Server) MoveDocument(ctx context.Context, req gen.MoveDocumentRequestObject) (gen.MoveDocumentResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.MoveItem(ctx, content.KindDocument, req.DocumentId, req.Body.CollectionId)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.MoveDocument200JSONResponse(q), nil
}

// ListDocumentVersions implements gen.StrictServerInterface.
func (s *Server) ListDocumentVersions(ctx context.Context, req gen.ListDocumentVersionsRequestObject) (gen.ListDocumentVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	list, err := svc.ListVersions(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.ListDocumentVersions200JSONResponse{Items: make([]gen.VersionSummary, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, toAPIVersionSummary(v))
	}
	return out, nil
}

// GetDocumentVersion implements gen.StrictServerInterface.
func (s *Server) GetDocumentVersion(ctx context.Context, req gen.GetDocumentVersionRequestObject) (gen.GetDocumentVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	v, err := svc.GetVersion(ctx, content.KindDocument, req.DocumentId, req.Version)
	if err != nil {
		return nil, contentError(err)
	}
	var def gen.DocumentDefinition
	if err := json.Unmarshal(v.Definition, &def); err != nil {
		return nil, fmt.Errorf("stored document definition: %w", err)
	}
	sum := toAPIVersionSummary(v.VersionSummary)
	return gen.GetDocumentVersion200JSONResponse{
		Version: sum.Version, Name: sum.Name, Description: sum.Description, Comment: sum.Comment,
		RestoredFrom: sum.RestoredFrom, CreatedBy: sum.CreatedBy, CreatedAt: sum.CreatedAt, Definition: def,
	}, nil
}

// RestoreDocumentVersion implements gen.StrictServerInterface.
func (s *Server) RestoreDocumentVersion(ctx context.Context, req gen.RestoreDocumentVersionRequestObject) (gen.RestoreDocumentVersionResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errMissingBody
	}
	item, err := svc.RestoreVersion(ctx, content.KindDocument, req.DocumentId, req.Version, req.Body.CurrentVersion)
	if err != nil {
		return nil, contentError(err)
	}
	q, err := toAPIDocument(item)
	if err != nil {
		return nil, err
	}
	return gen.RestoreDocumentVersion200JSONResponse(q), nil
}

// DiffDocumentVersions implements gen.StrictServerInterface.
func (s *Server) DiffDocumentVersions(ctx context.Context, req gen.DiffDocumentVersionsRequestObject) (gen.DiffDocumentVersionsResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	changes, err := svc.DiffVersions(ctx, content.KindDocument, req.DocumentId, req.Params.From, req.Params.To)
	if err != nil {
		return nil, contentError(err)
	}
	out := gen.DiffDocumentVersions200JSONResponse{Items: make([]gen.VersionChange, 0, len(changes))}
	for _, c := range changes {
		vc := gen.VersionChange{Path: c.Path}
		if c.Before != nil {
			vc.Before = c.Before
		}
		if c.After != nil {
			vc.After = c.After
		}
		out.Items = append(out.Items, vc)
	}
	return out, nil
}

// ListDocumentAccess implements gen.StrictServerInterface.
func (s *Server) ListDocumentAccess(ctx context.Context, req gen.ListDocumentAccessRequestObject) (gen.ListDocumentAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	grants, err := svc.ItemAccess(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	return gen.ListDocumentAccess200JSONResponse(toAPIGrants(grants)), nil
}

// SetDocumentAccess implements gen.StrictServerInterface.
func (s *Server) SetDocumentAccess(ctx context.Context, req gen.SetDocumentAccessRequestObject) (gen.SetDocumentAccessResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	p, level, err := fromAPIGrant(req.Body)
	if err != nil {
		return nil, err
	}
	if err := svc.SetItemAccess(ctx, content.KindDocument, req.DocumentId, p, level); err != nil {
		return nil, contentError(err)
	}
	return gen.SetDocumentAccess204Response{}, nil
}
