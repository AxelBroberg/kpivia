// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/input"
)

var errNoInput = clientError(http.StatusServiceUnavailable, "Input tables need the metadata database.")

func (s *Server) inputs() (*input.Service, error) {
	if s.deps.Input == nil {
		return nil, errNoInput
	}
	return s.deps.Input, nil
}

// inputError maps errors of input tables to client errors.
func inputError(err error) error {
	switch {
	case errors.Is(err, input.ErrNotFound):
		return errNotFound
	case errors.Is(err, input.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, input.ErrConflict), errors.Is(err, input.ErrVersion):
		return clientError(http.StatusConflict, err.Error())
	}
	return err
}

func toAPIInputColumn(c input.Column) gen.InputColumn {
	out := gen.InputColumn{Name: c.Name, Type: gen.InputColumnType(c.Type), Label: ptrIfSet(c.Label), Pattern: ptrIfSet(c.Pattern)}
	flag := func(b bool) *bool {
		if !b {
			return nil
		}
		return &b
	}
	out.Required, out.Unique, out.Personal, out.Restricted = flag(c.Required), flag(c.Unique), flag(c.Personal), flag(c.Restricted)
	if c.Min != nil {
		v := float32(*c.Min)
		out.Min = &v
	}
	if c.Max != nil {
		v := float32(*c.Max)
		out.Max = &v
	}
	out.MinLength, out.MaxLength = c.MinLength, c.MaxLength
	if len(c.Options) > 0 {
		o := c.Options
		out.Options = &o
	}
	return out
}

func fromAPIInputColumn(c gen.InputColumn) input.Column {
	out := input.Column{
		Name: c.Name, Label: deref(c.Label), Type: string(c.Type), Required: deref(c.Required), Unique: deref(c.Unique),
		Personal: deref(c.Personal), Restricted: deref(c.Restricted), MinLength: c.MinLength, MaxLength: c.MaxLength,
		Pattern: deref(c.Pattern), Options: deref(c.Options),
	}
	if c.Min != nil {
		v := float64(*c.Min)
		out.Min = &v
	}
	if c.Max != nil {
		v := float64(*c.Max)
		out.Max = &v
	}
	return out
}

func toAPIInputTable(t input.Table) gen.InputTable {
	cols := make([]gen.InputColumn, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = toAPIInputColumn(c)
	}
	return gen.InputTable{
		Id: t.ID, Slug: t.Slug, Name: t.Name, Description: t.Description, Columns: cols,
		ReadScope: gen.InputTableReadScope(t.ReadScope), WriteScope: gen.InputTableWriteScope(t.WriteScope),
		RetentionDays: t.RetentionDays, Version: t.Version, Level: gen.InputTableLevel(t.Level.String()),
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func fromAPIInputTable(in gen.InputTableInput) input.TableInput {
	out := input.TableInput{
		Slug: deref(in.Slug), Name: in.Name, Description: deref(in.Description), RetentionDays: in.RetentionDays, Version: deref(in.Version),
	}
	if in.ReadScope != nil {
		out.ReadScope = string(*in.ReadScope)
	}
	if in.WriteScope != nil {
		out.WriteScope = string(*in.WriteScope)
	}
	for _, c := range in.Columns {
		out.Columns = append(out.Columns, fromAPIInputColumn(c))
	}
	return out
}

func toAPIInputRow(r input.Row) gen.InputRow {
	return gen.InputRow{
		Id: r.ID, Values: r.Values, OwnerId: r.OwnerID, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// ListInputTables implements gen.StrictServerInterface.
func (s *Server) ListInputTables(ctx context.Context, _ gen.ListInputTablesRequestObject) (gen.ListInputTablesResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	ts, err := svc.ListTables(ctx)
	if err != nil {
		return nil, inputError(err)
	}
	out := gen.ListInputTables200JSONResponse{Items: make([]gen.InputTable, len(ts))}
	for i, t := range ts {
		out.Items[i] = toAPIInputTable(t)
	}
	return out, nil
}

// CreateInputTable implements gen.StrictServerInterface.
func (s *Server) CreateInputTable(ctx context.Context, r gen.CreateInputTableRequestObject) (gen.CreateInputTableResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	t, err := svc.CreateTable(ctx, fromAPIInputTable(*r.Body))
	if err != nil {
		return nil, inputError(err)
	}
	return gen.CreateInputTable201JSONResponse(toAPIInputTable(t)), nil
}

// GetInputTable implements gen.StrictServerInterface.
func (s *Server) GetInputTable(ctx context.Context, r gen.GetInputTableRequestObject) (gen.GetInputTableResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	t, err := svc.GetTable(ctx, r.TableId)
	if err != nil {
		return nil, inputError(err)
	}
	return gen.GetInputTable200JSONResponse(toAPIInputTable(t)), nil
}

// UpdateInputTable implements gen.StrictServerInterface.
func (s *Server) UpdateInputTable(ctx context.Context, r gen.UpdateInputTableRequestObject) (gen.UpdateInputTableResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	t, err := svc.UpdateTable(ctx, r.TableId, fromAPIInputTable(*r.Body))
	if err != nil {
		return nil, inputError(err)
	}
	return gen.UpdateInputTable200JSONResponse(toAPIInputTable(t)), nil
}

// DeleteInputTable implements gen.StrictServerInterface.
func (s *Server) DeleteInputTable(ctx context.Context, r gen.DeleteInputTableRequestObject) (gen.DeleteInputTableResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteTable(ctx, r.TableId); err != nil {
		return nil, inputError(err)
	}
	return gen.DeleteInputTable204Response{}, nil
}

// requireInputManage answers 404 for tables the caller cannot see and 403
// for tables they can see but not manage.
func (s *Server) requireInputManage(ctx context.Context, svc *input.Service, id uuid.UUID) error {
	t, err := svc.GetTable(ctx, id)
	if err != nil {
		return inputError(err)
	}
	if t.Level < authz.LevelManage {
		return s.deps.Authz.RequireResource(ctx, authz.LevelManage, authz.Resource{Type: input.ResourceType, ID: id})
	}
	return nil
}

// ListInputTableAccess implements gen.StrictServerInterface.
func (s *Server) ListInputTableAccess(ctx context.Context, r gen.ListInputTableAccessRequestObject) (gen.ListInputTableAccessResponseObject, error) {
	acc, err := s.access()
	if err != nil {
		return nil, err
	}
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if err := s.requireInputManage(ctx, svc, r.TableId); err != nil {
		return nil, err
	}
	grants, err := acc.ListGrants(ctx, authz.Resource{Type: input.ResourceType, ID: r.TableId})
	if err != nil {
		return nil, err
	}
	out := gen.ListInputTableAccess200JSONResponse{Grants: make([]gen.ResourceGrant, 0, len(grants))}
	for _, g := range grants {
		out.Grants = append(out.Grants, gen.ResourceGrant{
			Principal: gen.Principal{Type: gen.PrincipalType(g.Principal.Type), Id: g.Principal.ID},
			Level:     gen.ResourceGrantLevel(g.Level.String()),
		})
	}
	return out, nil
}

// SetInputTableAccess implements gen.StrictServerInterface.
func (s *Server) SetInputTableAccess(ctx context.Context, r gen.SetInputTableAccessRequestObject) (gen.SetInputTableAccessResponseObject, error) {
	acc, err := s.access()
	if err != nil {
		return nil, err
	}
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	if err := s.requireInputManage(ctx, svc, r.TableId); err != nil {
		return nil, err
	}
	p, err := toPrincipal(r.Body.Principal.Type, r.Body.Principal.Id)
	if err != nil {
		return nil, err
	}
	level := authz.LevelNone
	if r.Body.Level != gen.ResourceGrantLevelNone {
		l, ok := authz.ParseLevel(string(r.Body.Level))
		if !ok {
			return nil, authz.ErrInvalid
		}
		level = l
	}
	if err := acc.Grant(ctx, authz.Resource{Type: input.ResourceType, ID: r.TableId}, p, level); err != nil {
		return nil, err
	}
	return gen.SetInputTableAccess204Response{}, nil
}

// ListInputRows implements gen.StrictServerInterface.
func (s *Server) ListInputRows(ctx context.Context, r gen.ListInputRowsRequestObject) (gen.ListInputRowsResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	rows, err := svc.ListRows(ctx, r.TableId, r.Params.After, deref(r.Params.Limit))
	if err != nil {
		return nil, inputError(err)
	}
	out := gen.ListInputRows200JSONResponse{Items: make([]gen.InputRow, len(rows))}
	for i, row := range rows {
		out.Items[i] = toAPIInputRow(row)
	}
	return out, nil
}

// CreateInputRow implements gen.StrictServerInterface.
func (s *Server) CreateInputRow(ctx context.Context, r gen.CreateInputRowRequestObject) (gen.CreateInputRowResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	row, err := svc.InsertRow(ctx, r.TableId, r.Body.Values)
	if err != nil {
		return nil, inputError(err)
	}
	return gen.CreateInputRow201JSONResponse(toAPIInputRow(row)), nil
}

// UpdateInputRow implements gen.StrictServerInterface.
func (s *Server) UpdateInputRow(ctx context.Context, r gen.UpdateInputRowRequestObject) (gen.UpdateInputRowResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	if r.Body.Version == nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The version of the row is required.")
	}
	row, err := svc.UpdateRow(ctx, r.TableId, r.RowId, r.Body.Values, *r.Body.Version)
	if err != nil {
		return nil, inputError(err)
	}
	return gen.UpdateInputRow200JSONResponse(toAPIInputRow(row)), nil
}

// DeleteInputRow implements gen.StrictServerInterface.
func (s *Server) DeleteInputRow(ctx context.Context, r gen.DeleteInputRowRequestObject) (gen.DeleteInputRowResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteRow(ctx, r.TableId, r.RowId, r.Params.Version); err != nil {
		return nil, inputError(err)
	}
	return gen.DeleteInputRow204Response{}, nil
}

// ListInputHistory implements gen.StrictServerInterface.
func (s *Server) ListInputHistory(ctx context.Context, r gen.ListInputHistoryRequestObject) (gen.ListInputHistoryResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	hs, err := svc.History(ctx, r.TableId, r.Params.RowId, r.Params.Before, deref(r.Params.Limit))
	if err != nil {
		return nil, inputError(err)
	}
	out := gen.ListInputHistory200JSONResponse{Items: make([]gen.InputHistoryEntry, len(hs))}
	for i, h := range hs {
		e := gen.InputHistoryEntry{
			Seq: h.Seq, RowId: h.RowID, Version: h.Version, Op: gen.InputHistoryEntryOp(h.Op), ActorId: h.ActorID,
			Changed: h.Changed, At: h.At, ErasedAt: h.ErasedAt,
		}
		if h.Before != nil {
			e.Before = &h.Before
		}
		if h.After != nil {
			e.After = &h.After
		}
		out.Items[i] = e
	}
	return out, nil
}

// EraseInputTablePersonalData implements gen.StrictServerInterface.
func (s *Server) EraseInputTablePersonalData(ctx context.Context, r gen.EraseInputTablePersonalDataRequestObject) (gen.EraseInputTablePersonalDataResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	res, err := svc.Erase(ctx, r.TableId, input.ErasureInput{PersonID: r.Body.PersonId, RowIDs: deref(r.Body.RowIds)})
	if err != nil {
		return nil, inputError(err)
	}
	return gen.EraseInputTablePersonalData200JSONResponse{Rows: res.Rows, HistoryEntries: res.History}, nil
}

func toAPIPublication(p *input.Publication) gen.InputPublication {
	return gen.InputPublication{
		SourceId: p.SourceID, Table: p.Table, PublishedAt: p.PublishedAt, Pending: p.Pending, Error: p.Error,
	}
}

// GetInputPublication implements gen.StrictServerInterface.
func (s *Server) GetInputPublication(ctx context.Context, r gen.GetInputPublicationRequestObject) (gen.GetInputPublicationResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	t, err := svc.GetTable(ctx, r.TableId)
	if err != nil {
		return nil, inputError(err)
	}
	if t.Level < authz.LevelManage {
		return nil, authz.ErrDenied
	}
	if t.Publication == nil {
		return nil, errNotFound
	}
	return gen.GetInputPublication200JSONResponse(toAPIPublication(t.Publication)), nil
}

// PublishInputTable implements gen.StrictServerInterface.
func (s *Server) PublishInputTable(ctx context.Context, r gen.PublishInputTableRequestObject) (gen.PublishInputTableResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, errMissingBody
	}
	t, err := svc.Publish(ctx, r.TableId, r.Body.SourceId, r.Body.Table)
	if err != nil {
		return nil, inputError(err)
	}
	if t.Publication == nil {
		return nil, errNotFound
	}
	return gen.PublishInputTable200JSONResponse(toAPIPublication(t.Publication)), nil
}

// UnpublishInputTable implements gen.StrictServerInterface.
func (s *Server) UnpublishInputTable(ctx context.Context, r gen.UnpublishInputTableRequestObject) (gen.UnpublishInputTableResponseObject, error) {
	svc, err := s.inputs()
	if err != nil {
		return nil, err
	}
	if err := svc.Unpublish(ctx, r.TableId); err != nil {
		return nil, inputError(err)
	}
	return gen.UnpublishInputTable204Response{}, nil
}
