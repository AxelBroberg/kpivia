// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// Prompt is one request to a model.
type Prompt struct {
	System string
	User   string
}

// Provider completes a prompt with a language model.
type Provider interface {
	// Complete returns the model's text reply.
	Complete(ctx context.Context, p Prompt) (string, error)
	// Name identifies the provider and model for the audit log; it holds no
	// secret.
	Name() string
}

// ErrProvider wraps failures of the provider (network, status, malformed
// reply). The message never contains the API key.
var ErrProvider = errors.New("ai provider error")

const maxReplyBytes = 1 << 20

// OpenAICompatible talks to any server that implements the OpenAI chat
// completions API: Ollama, vLLM, llama.cpp, LiteLLM and the OpenAI API
// itself.
type OpenAICompatible struct {
	baseURL string
	model   string
	apiKey  string
	client  *http.Client
}

// ValidateBaseURL checks a provider URL. Plain http is accepted only for
// hosts on the local machine or a private network, so an API key is never
// sent in the clear across the internet.
func ValidateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("must be an http(s) URL without credentials, query or fragment")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if localHost(u.Hostname()) {
			return nil
		}
		return errors.New("plain http is only allowed for localhost and private network addresses; use https")
	}
	return errors.New("must start with http:// or https://")
}

func localHost(h string) bool {
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".internal") || strings.HasSuffix(h, ".local") {
		return true
	}
	if a, err := netip.ParseAddr(h); err == nil {
		return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast()
	}
	// A single-label name (a Docker or Kubernetes service) is not routable
	// across the internet.
	return !strings.Contains(h, ".")
}

// NewOpenAICompatible returns a provider for baseURL (which ends before
// /chat/completions, e.g. http://ollama:11434/v1). apiKey may be empty.
func NewOpenAICompatible(baseURL, model, apiKey string, timeout time.Duration) (*OpenAICompatible, error) {
	if err := ValidateBaseURL(baseURL); err != nil {
		return nil, fmt.Errorf("ai provider URL: %w", err)
	}
	if model == "" {
		return nil, errors.New("ai provider model is required")
	}
	return &OpenAICompatible{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		apiKey:  apiKey,
		client: &http.Client{
			Timeout: timeout,
			// A redirect would carry the API key to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext},
		},
	}, nil
}

// Name implements Provider.
func (o *OpenAICompatible) Name() string {
	u, _ := url.Parse(o.baseURL)
	return u.Host + "/" + o.model
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Complete implements Provider.
func (o *OpenAICompatible) Complete(ctx context.Context, p Prompt) (string, error) {
	body, err := json.Marshal(map[string]any{
		"model":       o.model,
		"temperature": 0,
		"stream":      false,
		"messages":    []chatMessage{{"system", p.System}, {"user", p.User}},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrProvider, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if o.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.apiKey)
	}
	resp, err := o.client.Do(req)
	if err != nil {
		// url.Error holds the URL, which has no secret (see ValidateBaseURL).
		return "", fmt.Errorf("%w: request failed: %w", ErrProvider, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: reading reply: %w", ErrProvider, err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: status %d", ErrProvider, resp.StatusCode)
	}
	if len(raw) > maxReplyBytes {
		return "", fmt.Errorf("%w: reply too large", ErrProvider)
	}
	var out struct {
		Choices []struct {
			Message chatMessage `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return "", fmt.Errorf("%w: unexpected reply format", ErrProvider)
	}
	return out.Choices[0].Message.Content, nil
}
