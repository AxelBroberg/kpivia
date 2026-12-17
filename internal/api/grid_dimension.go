// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/grid"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// SaveGridGroupAsDimension adds a group made in the grid to a semantic model
// as a dimension. The change is an ordinary model update, versioned, checked by the
// model validator and audited by the store, plus a dedicated audit event that
// names the dimension and the method that made it.
func (s *Server) SaveGridGroupAsDimension(ctx context.Context, r gen.SaveGridGroupAsDimensionRequestObject) (gen.SaveGridGroupAsDimensionResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	if s.deps.DataSources == nil {
		return nil, errNoSemantic
	}
	if r.Body == nil {
		return nil, clientError(http.StatusBadRequest, "The request body is required.")
	}
	cur, err := st.GetByName(ctx, r.Body.Model)
	if err != nil {
		return nil, err
	}
	src, err := s.dataSourceByName(ctx, cur.Model.DataSource)
	if err != nil {
		return nil, err
	}
	d, err := s.dialectOf(src.Kind)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(r.Body.Bucket)
	if err != nil {
		return nil, clientError(http.StatusBadRequest, err.Error())
	}
	var bk grid.BucketStep
	if err := json.Unmarshal(raw, &bk); err != nil {
		return nil, clientError(http.StatusBadRequest, err.Error())
	}
	dim := r.Body.Dimension
	next, err := addGroupDimension(cur.Model, d, &bk, dim.Name, deref(dim.Label), deref(dim.Description))
	if err != nil {
		return nil, clientError(http.StatusUnprocessableEntity, err.Error())
	}
	// The expression is raw SQL that runs for everyone who queries the model.
	if err := s.requireRawSQL(ctx, next); err != nil {
		return nil, err
	}
	stored, warnings, err := st.UpdateWithEvent(ctx, cur.ID, r.Body.Version, next, actorID(ctx),
		"semantic.dimension.create_from_group", map[string]any{"dimension": dim.Name, "method": string(bk.Method)})
	if err != nil {
		return nil, err
	}
	out, err := toAPIModel(stored, warnings)
	return gen.SaveGridGroupAsDimension200JSONResponse(out), err
}

// addGroupDimension returns a copy of m with a new dimension holding the
// group. Only plain-column dimensions can be used by the group.
func addGroupDimension(m *semantic.Model, d semantic.Dialect, bk *grid.BucketStep, name, label, desc string) (*semantic.Model, error) {
	if !semantic.ValidName(name) {
		return nil, fmt.Errorf("%q is not a valid dimension name: use lower-case letters, digits and underscores, starting with a letter", name)
	}
	var cols []grid.Column
	src := map[string]string{}
	for _, dim := range m.Dimensions {
		if dim.Expr != "" {
			continue
		}
		col := dim.Column
		if col == "" {
			col = dim.Name
		}
		cols = append(cols, grid.Column{Name: dim.Name, Type: dim.Type, IsGroup: true})
		src[dim.Name] = col
	}
	de, err := grid.BucketDimension(d, cols, src, bk)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	next := &semantic.Model{}
	if err := json.Unmarshal(raw, next); err != nil {
		return nil, errors.New("the model could not be copied")
	}
	next.Dimensions = append(next.Dimensions, &semantic.Dimension{
		Name: name, Label: label, Description: desc, Type: de.Type, Expr: de.Expr,
	})
	return next, nil
}
