// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/lineage"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dialect"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
)

// errNoSemantic is returned by semantic operations when the server runs
// without a database (only in tests of unrelated modules).
var errNoSemantic = errors.New("the semantic layer is not configured")

func (s *Server) semanticStore() (*store.Store, error) {
	if s.deps.Semantic == nil {
		return nil, errNoSemantic
	}
	return s.deps.Semantic, nil
}

// badRequestError is a request that is well-formed JSON but cannot be
// converted to the domain type; its message is safe to return.
type badRequestError struct{ msg string }

func (e *badRequestError) Error() string { return e.msg }

// policyValidationError marks validation errors of the data policies, so
// that they get their own problem code.
type policyValidationError struct{ err *semantic.ValidationError }

func (e *policyValidationError) Error() string { return e.err.Error() }
func (e *policyValidationError) Unwrap() error { return e.err }

// semanticProblem maps errors of the semantic layer to problem details.
func semanticProblem(err error) (problem.Details, bool) {
	mk := func(status int, code, detail string) problem.Details {
		d := problem.New(status, detail)
		d.Code = code
		return d
	}
	var br *badRequestError
	if errors.As(err, &br) {
		return mk(http.StatusBadRequest, "invalid_request", br.msg), true
	}
	var ve *semantic.ValidationError
	if errors.As(err, &ve) {
		code, detail := "invalid_model", "The model is not valid."
		var pe *policyValidationError
		if errors.As(err, &pe) {
			code, detail = "invalid_policies", "The data policies are not valid."
		}
		d := mk(http.StatusUnprocessableEntity, code, detail)
		d.Extensions = map[string]any{"issues": toAPIIssues(ve.Issues)}
		return d, true
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return mk(http.StatusNotFound, "not_found", "The semantic model does not exist."), true
	case errors.Is(err, store.ErrConflict):
		return mk(http.StatusConflict, "conflict", "It was changed by someone else, or the name is taken. Reload and try again."), true
	case errors.Is(err, semantic.ErrPolicyDenied):
		return mk(http.StatusForbidden, "policy_denied", "A data policy does not allow this query."), true
	case errors.Is(err, semantic.ErrInvalidQuery):
		// Compiler messages name only fields of the query and models.
		return mk(http.StatusUnprocessableEntity, "invalid_query", err.Error()), true
	}
	return problem.Details{}, false
}

// toAPI re-encodes a domain value as its API type.
func toAPI[Out any](in any) (Out, error) {
	var out Out
	b, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

func toAPIIssues(is semantic.Issues) []gen.SemanticIssue {
	out := make([]gen.SemanticIssue, 0, len(is))
	for _, i := range is {
		out = append(out, gen.SemanticIssue{Severity: gen.SemanticIssueSeverity(i.Severity), Path: i.Path, Message: i.Message})
	}
	return out
}

func toAPIModel(m store.Model, warnings semantic.Issues) (gen.SemanticModel, error) {
	def, err := toAPI[gen.SemanticModelDefinition](m.Model)
	if err != nil {
		return gen.SemanticModel{}, err
	}
	out := gen.SemanticModel{
		Id: m.ID, Version: int32(m.Version), Model: def, //nolint:gosec // Versions are small positive integers.
		CreatedBy: m.CreatedBy, UpdatedBy: m.UpdatedBy, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
	if warnings != nil {
		w := toAPIIssues(warnings)
		out.Warnings = &w
	}
	return out, nil
}

// requireRawSQL checks that the caller may save m: raw SQL in a model runs
// for everyone who queries it, so it needs the SQL editor's permission.
func (s *Server) requireRawSQL(ctx context.Context, m *semantic.Model) error {
	if !m.UsesRawSQL() {
		return nil
	}
	if s.deps.Authz == nil {
		return authz.ErrDenied
	}
	return s.deps.Authz.Require(ctx, authz.QuerySQL)
}

// actorID is the signed-in user, recorded as the author of a change.
func actorID(ctx context.Context) *uuid.UUID {
	if u, ok := auth.CurrentUser(ctx); ok {
		return &u.ID
	}
	return nil
}

// ListSemanticModels lists all models.
func (s *Server) ListSemanticModels(ctx context.Context, _ gen.ListSemanticModelsRequestObject) (gen.ListSemanticModelsResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	ms, err := st.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListSemanticModels200JSONResponse, 0, len(ms))
	for _, m := range ms {
		am, err := toAPIModel(m, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, am)
	}
	return out, nil
}

// CreateSemanticModel validates and stores a new model. Models with raw SQL
// also need query.sql.
func (s *Server) CreateSemanticModel(ctx context.Context, r gen.CreateSemanticModelRequestObject) (gen.CreateSemanticModelResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	m, err := modelFromAPI(r.Body)
	if err != nil {
		return nil, err
	}
	if err := s.requireRawSQL(ctx, m); err != nil {
		return nil, err
	}
	stored, warnings, err := st.Create(ctx, m, actorID(ctx))
	if err != nil {
		return nil, err
	}
	out, err := toAPIModel(stored, warnings)
	return gen.CreateSemanticModel201JSONResponse(out), err
}

// GetSemanticModel returns one model.
func (s *Server) GetSemanticModel(ctx context.Context, r gen.GetSemanticModelRequestObject) (gen.GetSemanticModelResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	m, err := st.Get(ctx, r.ModelId)
	if err != nil {
		return nil, err
	}
	out, err := toAPIModel(m, nil)
	return gen.GetSemanticModel200JSONResponse(out), err
}

// UpdateSemanticModel replaces a model's definition.
func (s *Server) UpdateSemanticModel(ctx context.Context, r gen.UpdateSemanticModelRequestObject) (gen.UpdateSemanticModelResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	m, err := modelFromAPI(&r.Body.Model)
	if err != nil {
		return nil, err
	}
	if err := s.requireRawSQL(ctx, m); err != nil {
		return nil, err
	}
	// Breaking changes: refuse them for certified models when the instance
	// says so, and tell the owners of affected content after a save.
	var changes []lineage.FieldChange
	if before, err := st.Get(ctx, r.ModelId); err == nil {
		changes = lineage.DiffModel(r.ModelId.String(), before.Model, m)
		if s.blocksChange(before.Model, m, changes) {
			return nil, clientError(http.StatusConflict, "This model is certified and the change would break content that depends on it. Remove the certification first, or avoid the breaking change (see the lineage preview).")
		}
	}
	stored, warnings, err := st.Update(ctx, r.ModelId, int(r.Body.Version), m, actorID(ctx))
	if err != nil {
		return nil, err
	}
	if len(changes) > 0 {
		detached := context.WithoutCancel(ctx)
		go func() {
			nctx, cancel := context.WithTimeout(detached, 2*time.Minute)
			defer cancel()
			s.notifyOwners(nctx, r.ModelId, m.Name, changes, actorID(ctx))
		}()
	}
	out, err := toAPIModel(stored, warnings)
	return gen.UpdateSemanticModel200JSONResponse(out), err
}

// DeleteSemanticModel deletes a model.
func (s *Server) DeleteSemanticModel(ctx context.Context, r gen.DeleteSemanticModelRequestObject) (gen.DeleteSemanticModelResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	if r.Params.Version == nil {
		return nil, &badRequestError{msg: "the version query parameter is required"}
	}
	if _, err := st.Delete(ctx, r.ModelId, int(*r.Params.Version)); err != nil {
		return nil, err
	}
	return gen.DeleteSemanticModel204Response{}, nil
}

// ListSemanticModelVersions lists a model's saved versions.
func (s *Server) ListSemanticModelVersions(ctx context.Context, r gen.ListSemanticModelVersionsRequestObject) (gen.ListSemanticModelVersionsResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	if _, err := st.Get(ctx, r.ModelId); err != nil {
		return nil, err
	}
	vs, err := st.Versions(ctx, r.ModelId)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListSemanticModelVersions200JSONResponse, 0, len(vs))
	for _, v := range vs {
		def, err := toAPI[gen.SemanticModelDefinition](v.Model)
		if err != nil {
			return nil, err
		}
		out = append(out, gen.SemanticModelVersion{Version: int32(v.Version), Model: def, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt}) //nolint:gosec // Versions are small positive integers.
	}
	return out, nil
}

// ValidateSemanticModel checks a draft model without storing it.
func (s *Server) ValidateSemanticModel(ctx context.Context, r gen.ValidateSemanticModelRequestObject) (gen.ValidateSemanticModelResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	m, err := modelFromAPI(&r.Body.Model)
	if err != nil {
		return nil, err
	}
	issues, err := st.Check(ctx, m, r.Body.Replaces)
	if err != nil {
		return nil, err
	}
	return gen.ValidateSemanticModel200JSONResponse{Valid: !issues.HasErrors(), Issues: toAPIIssues(issues)}, nil
}

// CompileSemanticQuery previews the SQL of a query, optionally against a
// draft model. It runs nothing and applies no data policies.
func (s *Server) CompileSemanticQuery(ctx context.Context, r gen.CompileSemanticQueryRequestObject) (gen.CompileSemanticQueryResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	d, ok := dialect.ByName(string(r.Body.Dialect))
	if !ok {
		return nil, &badRequestError{msg: fmt.Sprintf("unknown dialect %q", r.Body.Dialect)}
	}
	q, err := queryFromAPI(r.Body.Query)
	if err != nil {
		return nil, err
	}
	p, err := st.Project(ctx)
	if err != nil {
		return nil, err
	}
	if r.Body.Draft != nil {
		draft, err := modelFromAPI(r.Body.Draft)
		if err != nil {
			return nil, err
		}
		replaced := false
		for i, m := range p.Models {
			if m.Name == draft.Name {
				p.Models[i], replaced = draft, true
			}
		}
		if !replaced {
			p.Models = append(p.Models, draft)
		}
	}
	// Compiling needs a valid project; report the draft's problems as such.
	if err := semantic.Validate(p, semantic.ValidateOptions{}).Err(); err != nil {
		return nil, err
	}
	c, err := semantic.Compile(p, d, q, semantic.CompileOptions{})
	if err != nil {
		return nil, err
	}
	out := gen.CompileSemanticQuery200JSONResponse{Sql: c.SQL, Parameters: make([]*gen.ResultCell, len(c.Args))}
	for i, a := range c.Args {
		v := previewValue(a)
		out.Parameters[i] = &v
	}
	for _, col := range c.Columns {
		oc := struct {
			Field string                               `json:"field"`
			Grain *gen.SemanticTimeGrain               `json:"grain,omitempty"`
			Kind  gen.CompiledSemanticQueryColumnsKind `json:"kind"`
			Name  string                               `json:"name"`
			Type  string                               `json:"type"`
		}{Field: col.Field, Kind: gen.CompiledSemanticQueryColumnsKind(col.Kind), Name: col.Name, Type: string(col.Type)}
		if col.Grain != "" {
			g := gen.SemanticTimeGrain(col.Grain)
			oc.Grain = &g
		}
		out.Columns = append(out.Columns, oc)
	}
	return out, nil
}

// previewValue encodes a bound parameter as in QueryResult: integers beyond
// the IEEE 754 safe range as strings, times in RFC 3339.
func previewValue(a any) gen.ResultCell {
	const maxSafe = 1<<53 - 1
	switch v := a.(type) {
	case int64:
		if v > maxSafe || v < -maxSafe {
			return fmt.Sprint(v)
		}
		return v
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return fmt.Sprint(v)
		}
		return v
	case time.Time:
		return v.Format(time.RFC3339Nano)
	case string, bool, nil:
		return v
	case fmt.Stringer:
		return v.String()
	}
	return fmt.Sprint(a)
}

// GetDataPolicies returns the data policies.
func (s *Server) GetDataPolicies(ctx context.Context, _ gen.GetDataPoliciesRequestObject) (gen.GetDataPoliciesResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	p, err := st.Policies(ctx)
	if err != nil {
		return nil, err
	}
	out, err := toAPIPolicies(p)
	return gen.GetDataPolicies200JSONResponse(out), err
}

// SaveDataPolicies validates and replaces the data policies.
func (s *Server) SaveDataPolicies(ctx context.Context, r gen.SaveDataPoliciesRequestObject) (gen.SaveDataPoliciesResponseObject, error) {
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	ps, err := policiesFromAPI(r.Body.Policies)
	if err != nil {
		return nil, err
	}
	p, _, err := st.SavePolicies(ctx, int(r.Body.Version), ps, actorID(ctx))
	var ve *semantic.ValidationError
	if errors.As(err, &ve) {
		return nil, &policyValidationError{err: ve}
	}
	if err != nil {
		return nil, err
	}
	out, err := toAPIPolicies(p)
	return gen.SaveDataPolicies200JSONResponse(out), err
}

func toAPIPolicies(p store.Policies) (gen.DataPolicies, error) {
	def, err := toAPI[gen.DataPolicyDefinition](p.Set)
	if err != nil {
		return gen.DataPolicies{}, err
	}
	out := gen.DataPolicies{Version: int32(p.Version), Policies: def, UpdatedBy: p.UpdatedBy} //nolint:gosec // Versions are small positive integers.
	if !p.UpdatedAt.IsZero() {
		out.UpdatedAt = &p.UpdatedAt
	}
	return out, nil
}
