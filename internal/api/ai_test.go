// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/ai"
	"github.com/AxelBroberg/kpivia/internal/api/gen"
)

type stubProvider struct{}

func (stubProvider) Name() string { return "host/model" }
func (stubProvider) Complete(context.Context, ai.Prompt) (string, error) {
	return "", nil
}

func TestAIStatusAndDisabled(t *testing.T) {
	off := &Server{}
	st, err := off.GetAiStatus(context.Background(), gen.GetAiStatusRequestObject{})
	if err != nil || st.(gen.GetAiStatus200JSONResponse).Enabled {
		t.Fatalf("disabled status = %+v, %v", st, err)
	}
	_, err = off.AskAiQuestion(context.Background(), gen.AskAiQuestionRequestObject{Body: &gen.AiQuestionRequest{Question: "x"}})
	var he *httpError
	if !errors.As(err, &he) || he.status != http.StatusNotFound {
		t.Errorf("disabled ask = %v, want 404", err)
	}

	on := &Server{deps: Deps{AI: &ai.Assistant{Provider: stubProvider{}}}}
	st, err = on.GetAiStatus(context.Background(), gen.GetAiStatusRequestObject{})
	got := st.(gen.GetAiStatus200JSONResponse)
	if err != nil || !got.Enabled || got.Provider == nil || *got.Provider != "host/model" {
		t.Errorf("enabled status = %+v, %v", got, err)
	}
}

func TestAIError(t *testing.T) {
	for err, want := range map[error]int{
		fmt.Errorf("%w: ask a question", ai.ErrInvalidQuestion): http.StatusUnprocessableEntity,
		ai.ErrNoData: http.StatusUnprocessableEntity,
		fmt.Errorf("%w: no such data", ai.ErrUnanswerable):                  http.StatusUnprocessableEntity,
		fmt.Errorf("%w: unknown measure", ai.ErrBadReply):                   http.StatusUnprocessableEntity,
		fmt.Errorf("%w: status 500 with the prompt echoed", ai.ErrProvider): http.StatusBadGateway,
	} {
		var he *httpError
		if got := aiError(err); !errors.As(got, &he) || he.status != want {
			t.Errorf("%v: got %v, want %d", err, got, want)
		}
	}
	var he *httpError
	if errors.As(aiError(fmt.Errorf("%w: boom", ai.ErrProvider)), &he) && he.detail != "The AI provider could not answer. Try again later or ask an administrator to check it." {
		t.Errorf("provider detail leaks: %q", he.detail)
	}
	other := errors.New("audit unavailable")
	if !errors.Is(aiError(other), other) {
		t.Error("other errors pass through")
	}
}

func TestAIExplainNeedsTheDataSwitch(t *testing.T) {
	for name, s := range map[string]*Server{
		"disabled": {},
		"no data":  {deps: Deps{AI: &ai.Assistant{Provider: stubProvider{}}}},
	} {
		_, err := s.ExplainAiResults(context.Background(), gen.ExplainAiResultsRequestObject{Body: &gen.AiExplainRequest{}})
		var he *httpError
		if !errors.As(err, &he) || he.status != http.StatusNotFound {
			t.Errorf("%s: err = %v, want 404", name, err)
		}
	}
	on := &Server{deps: Deps{AI: &ai.Assistant{Provider: stubProvider{}, ShareData: true}}}
	st, _ := on.GetAiStatus(context.Background(), gen.GetAiStatusRequestObject{})
	if d := st.(gen.GetAiStatus200JSONResponse).DataSharing; d == nil || !*d {
		t.Errorf("dataSharing = %v", d)
	}
}
