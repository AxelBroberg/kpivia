// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/ai"
	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
)

var errAIDisabled = clientError(http.StatusNotFound, "The AI assistant is not enabled.")

// GetAiStatus implements gen.StrictServerInterface.
func (s *Server) GetAiStatus(_ context.Context, _ gen.GetAiStatusRequestObject) (gen.GetAiStatusResponseObject, error) {
	if s.deps.AI == nil {
		return gen.GetAiStatus200JSONResponse{Enabled: false}, nil
	}
	name := s.deps.AI.Provider.Name()
	return gen.GetAiStatus200JSONResponse{Enabled: true, Provider: &name}, nil
}

// AskAiQuestion implements gen.StrictServerInterface.
func (s *Server) AskAiQuestion(ctx context.Context, r gen.AskAiQuestionRequestObject) (gen.AskAiQuestionResponseObject, error) {
	if s.deps.AI == nil {
		return nil, errAIDisabled
	}
	user, ok := auth.CurrentUser(ctx)
	if !ok {
		return nil, authz.ErrUnauthenticated
	}
	if !s.aiLimit.allow(user.ID.String(), time.Now()) {
		return nil, clientError(http.StatusTooManyRequests, "Too many questions. Wait a moment and try again.")
	}
	st, err := s.semanticStore()
	if err != nil {
		return nil, err
	}
	if s.deps.DataSources == nil {
		return nil, errNoSemantic
	}
	p, err := st.Project(ctx)
	if err != nil {
		return nil, err
	}
	// Describe only models on data sources the caller may view; Filter does
	// not audit a denial, which would only be noise here.
	srcs, err := s.deps.DataSources.List(ctx)
	if err != nil {
		return nil, dataSourceError(err)
	}
	ids := make([]uuid.UUID, 0, len(srcs))
	for _, src := range srcs {
		ids = append(ids, src.ID)
	}
	viewable, err := s.checker().Filter(ctx, authz.LevelView, dataSourceResource, ids)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, src := range srcs {
		if slices.Contains(viewable, src.ID) {
			allowed[src.Name] = true
		}
	}
	cat := ai.BuildCatalog(p, func(ds string) bool { return allowed[ds] })

	actor := audit.Actor{Type: audit.ActorUser, ID: user.ID.String(), Name: user.Email}
	ans, err := s.deps.AI.Ask(ctx, actor, r.Body.Question, cat)
	if err != nil {
		return nil, aiError(err)
	}
	sq, err := toAPI[gen.SemanticQuery](ans.Query)
	if err != nil {
		return nil, err
	}
	return gen.AskAiQuestion200JSONResponse{Query: sq, Explanation: ans.Explanation, Provider: ans.Provider}, nil
}

// aiError maps assistant errors onto problem responses. Provider failures
// are reported without detail beyond a status class: the provider's reply
// may echo the prompt.
func aiError(err error) error {
	switch {
	case errors.Is(err, ai.ErrInvalidQuestion), errors.Is(err, ai.ErrNoData),
		errors.Is(err, ai.ErrUnanswerable), errors.Is(err, ai.ErrBadReply):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ai.ErrProvider):
		return clientError(http.StatusBadGateway, "The AI provider could not answer. Try again later or ask an administrator to check it.")
	}
	return err
}
