// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/ai"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// testProject is the demo sales model plus fields that must never reach a
// model: a hidden measure, a deprecated dimension, personal data, and a
// model on a data source the person may not see.
func testProject() *semantic.Project {
	return &semantic.Project{Version: 1, Models: []*semantic.Model{
		{
			Name: "sales", Label: "Sales", DataSource: "warehouse",
			Dimensions: []*semantic.Dimension{
				{Name: "order_date", Type: semantic.TypeDate, Label: "Order date"},
				{Name: "region", Type: semantic.TypeString},
				{Name: "country", Type: semantic.TypeString},
				{Name: "product", Type: semantic.TypeString},
				{Name: "customer_email", Type: semantic.TypeString, PII: semantic.PIIEmail},
				{Name: "old_region", Type: semantic.TypeString, Deprecated: true},
			},
			Measures: []*semantic.Measure{
				{Name: "revenue", Agg: semantic.AggSum, Label: "Revenue"},
				{Name: "orders", Agg: semantic.AggCount},
				{Name: "avg_order_value", Agg: semantic.AggAvg},
				{Name: "cost", Agg: semantic.AggSum, Hidden: true},
			},
			Segments: []*semantic.Segment{{Name: "enterprise", Label: "Enterprise customers"}},
		},
		{
			Name: "salaries", DataSource: "hr",
			Measures: []*semantic.Measure{{Name: "total", Agg: semantic.AggSum}},
		},
	}}
}

func catalog() *ai.Catalog {
	return ai.BuildCatalog(testProject(), func(ds string) bool { return ds == "warehouse" })
}

type fakeProvider struct {
	reply string
	err   error
	got   ai.Prompt
	calls int
}

func (f *fakeProvider) Name() string { return "fake/model" }
func (f *fakeProvider) Complete(_ context.Context, p ai.Prompt) (string, error) {
	f.calls++
	f.got = p
	return f.reply, f.err
}

type recorder struct {
	events []audit.Event
	failOn string
}

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	if err := e.Validate(); err != nil {
		return err
	}
	if e.Action == r.failOn {
		return errors.New("audit unavailable")
	}
	r.events = append(r.events, e)
	return nil
}

var actor = audit.Actor{Type: audit.ActorUser, ID: "u1", Name: "ada@example.com"}

func ask(t *testing.T, p ai.Provider, rec audit.Recorder, q string) (*ai.Answer, error) {
	t.Helper()
	a := &ai.Assistant{Provider: p, Audit: rec, Now: func() time.Time { return time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC) }}
	return a.Ask(context.Background(), actor, q, catalog())
}

func TestCatalogLeavesOutWhatMustNotLeave(t *testing.T) {
	p := &fakeProvider{reply: `{"error":"x"}`}
	_, _ = ask(t, p, audit.Nop{}, "anything")
	sys := p.got.System
	for _, want := range []string{"sales.revenue", "sales.order_date", "sales.enterprise", "Enterprise customers", "Today is 2026-12-17"} {
		if !strings.Contains(sys, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	for _, bad := range []string{"customer_email", "old_region", "sales.cost", "salaries", "warehouse", "hr"} {
		if strings.Contains(sys, bad) {
			t.Errorf("prompt leaks %q", bad)
		}
	}
	if p.got.User != "anything" {
		t.Errorf("user prompt = %q", p.got.User)
	}
}

func TestAskAcceptsAValidQueryAndAuditsBothSides(t *testing.T) {
	rec := &recorder{}
	p := &fakeProvider{reply: "Sure!\n```json\n" + `{"query":{"measures":["sales.revenue"],"dimensions":[{"field":"sales.order_date","grain":"month"}],"sort":[{"field":"sales.order_date","grain":"month"}],"limit":5000},"explanation":"Revenue\nper month."}` + "\n```"}
	ans, err := ask(t, p, rec, "Revenue by month, ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if ans.Query.Limit != ai.MaxLimit || ans.Explanation != "Revenue per month." || ans.Provider != "fake/model" {
		t.Errorf("answer = %+v", ans)
	}
	if len(rec.events) != 2 || rec.events[0].Action != "ai.prompt" || rec.events[1].Action != "ai.response" {
		t.Fatalf("events = %+v", rec.events)
	}
	if rec.events[0].Details["question"] != "Revenue by month, ada@example.com" || rec.events[0].Details["data_rows_shared"] != false {
		t.Errorf("prompt event = %+v", rec.events[0].Details)
	}
	if !strings.Contains(rec.events[1].Details["response"].(string), "sales.revenue") {
		t.Errorf("response event = %+v", rec.events[1].Details)
	}
}

func TestAskFailsClosedWhenAuditFails(t *testing.T) {
	p := &fakeProvider{reply: `{"query":{"measures":["sales.revenue"]}}`}
	if _, err := ask(t, p, &recorder{failOn: "ai.prompt"}, "revenue"); err == nil {
		t.Fatal("want an error")
	}
	if p.calls != 0 {
		t.Error("the provider was called although the prompt could not be audited")
	}
	if _, err := ask(t, p, &recorder{failOn: "ai.response"}, "revenue"); err == nil {
		t.Fatal("want an error when the response cannot be audited")
	}
}

func TestAskRejectsUnsafeOrInvalidQueries(t *testing.T) {
	cases := map[string]string{
		"unknown measure":   `{"query":{"measures":["sales.cost"]}}`,
		"pii dimension":     `{"query":{"measures":["sales.revenue"],"dimensions":[{"field":"sales.customer_email"}]}}`,
		"other source":      `{"query":{"measures":["salaries.total"]}}`,
		"grain on string":   `{"query":{"measures":["sales.revenue"],"dimensions":[{"field":"sales.region","grain":"month"}]}}`,
		"unknown op":        `{"query":{"measures":["sales.revenue"],"filters":[{"field":"sales.region","op":"sql","values":["x"]}]}}`,
		"filter group":      `{"query":{"measures":["sales.revenue"],"filters":[{"op":"or","filters":[]}]}}`,
		"object value":      `{"query":{"measures":["sales.revenue"],"filters":[{"field":"sales.region","op":"eq","values":[{"a":1}]}]}}`,
		"wrong value count": `{"query":{"measures":["sales.revenue"],"filters":[{"field":"sales.order_date","op":"between","values":["2025-01-01"]}]}}`,
		"unselected sort":   `{"query":{"measures":["sales.revenue"],"sort":[{"field":"sales.orders"}]}}`,
		"unknown segment":   `{"query":{"measures":["sales.revenue"],"segments":["sales.nope"]}}`,
		"empty query":       `{"query":{}}`,
		"no json":           `I think revenue is high.`,
		"not json":          `{"query": nope}`,
		"no query":          `{"explanation":"hi"}`,
		"sql smuggled in":   `{"query":{"measures":["sales.revenue; DROP TABLE x"]}}`,
		"filter on pii":     `{"query":{"measures":["sales.revenue"],"filters":[{"field":"sales.customer_email","op":"eq","values":["a"]}]}}`,
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			_, err := ask(t, &fakeProvider{reply: reply}, rec, "q")
			if !errors.Is(err, ai.ErrBadReply) {
				t.Fatalf("err = %v, want ErrBadReply", err)
			}
			if len(rec.events) != 2 || rec.events[1].Outcome != audit.Failure {
				t.Errorf("events = %+v", rec.events)
			}
		})
	}
}

func TestAskDropsPartsThatAreNotAllowed(t *testing.T) {
	reply := `{"query":{"measures":["sales.revenue"],"offset":10,"distinct":true,"time_zone":"x","parameters":{"a":1},"where":{"op":"or"}}}`
	ans, err := ask(t, &fakeProvider{reply: reply}, audit.Nop{}, "q")
	if err != nil {
		t.Fatal(err)
	}
	q := ans.Query
	if q.Offset != 0 || q.Distinct || q.TimeZone != "" || q.Parameters != nil || q.Where != nil || q.Limit != ai.DefaultLimit {
		t.Errorf("query = %+v", q)
	}
}

func TestAskUnanswerableAndProviderErrors(t *testing.T) {
	rec := &recorder{}
	_, err := ask(t, &fakeProvider{reply: `{"error":"no such data"}`}, rec, "salaries?")
	if !errors.Is(err, ai.ErrUnanswerable) || !strings.Contains(err.Error(), "no such data") {
		t.Errorf("err = %v", err)
	}
	if rec.events[1].Outcome != audit.Success || rec.events[1].Details["result"] != "unanswerable" {
		t.Errorf("event = %+v", rec.events[1])
	}
	rec = &recorder{}
	_, err = ask(t, &fakeProvider{err: ai.ErrProvider}, rec, "q")
	if !errors.Is(err, ai.ErrProvider) || rec.events[1].Outcome != audit.Failure {
		t.Errorf("err = %v events = %+v", err, rec.events)
	}
}

func TestAskRejectsBadQuestions(t *testing.T) {
	p := &fakeProvider{}
	for _, q := range []string{"", "   ", strings.Repeat("x", ai.MaxQuestionRunes+1), "a\x00b"} {
		if _, err := ask(t, p, audit.Nop{}, q); !errors.Is(err, ai.ErrInvalidQuestion) {
			t.Errorf("%q: err = %v", q, err)
		}
	}
	a := &ai.Assistant{Provider: p, Audit: audit.Nop{}}
	empty := ai.BuildCatalog(testProject(), func(string) bool { return false })
	if _, err := a.Ask(context.Background(), actor, "revenue", empty); !errors.Is(err, ai.ErrNoData) {
		t.Errorf("err = %v", err)
	}
	if p.calls != 0 {
		t.Error("provider called for an invalid ask")
	}
}

func TestValidateBaseURL(t *testing.T) {
	ok := []string{"https://api.openai.com/v1", "http://localhost:11434/v1", "http://127.0.0.1:8000/v1", "http://ollama:11434/v1", "http://10.1.2.3/v1", "http://gpu.internal/v1"}
	bad := []string{"", "ftp://x", "http://api.example.com/v1", "http://8.8.8.8/v1", "https://user:pw@x.com/v1", "https://x.com/v1?key=1", "https:///v1"}
	for _, u := range ok {
		if err := ai.ValidateBaseURL(u); err != nil {
			t.Errorf("%q: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := ai.ValidateBaseURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}

func TestOpenAICompatible(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"hello"}}]}`))
	}))
	defer srv.Close()
	p, err := ai.NewOpenAICompatible(srv.URL+"/v1/", "m1", "secret-key", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.Complete(context.Background(), ai.Prompt{System: "s", User: "u"})
	if err != nil || out != "hello" {
		t.Fatalf("out = %q err = %v", out, err)
	}
	if gotAuth != "Bearer secret-key" || gotPath != "/v1/chat/completions" || gotBody["model"] != "m1" {
		t.Errorf("auth=%q path=%q body=%v", gotAuth, gotPath, gotBody)
	}
	if strings.Contains(p.Name(), "secret-key") {
		t.Error("name leaks the key")
	}
}

func TestOpenAICompatibleErrorsDoNotLeakKeyOrFollowRedirects(t *testing.T) {
	var hits int
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	p, _ := ai.NewOpenAICompatible(srv.URL, "m", "secret-key", 5*time.Second)
	_, err := p.Complete(context.Background(), ai.Prompt{})
	if !errors.Is(err, ai.ErrProvider) || strings.Contains(err.Error(), "secret-key") || hits != 0 {
		t.Errorf("err = %v hits = %d", err, hits)
	}
}

// benchmarkFile holds the gold queries.
type benchmarkFile struct {
	Cases []struct {
		Q            string          `json:"q"`
		Gold         *semantic.Query `json:"gold"`
		Unanswerable bool            `json:"unanswerable"`
	} `json:"cases"`
}

// scripted replies with the gold query of the question it is asked.
type scripted struct{ bench benchmarkFile }

func (s scripted) Name() string { return "gold/oracle" }
func (s scripted) Complete(_ context.Context, p ai.Prompt) (string, error) {
	for _, c := range s.bench.Cases {
		if c.Q == p.User {
			if c.Unanswerable {
				return `{"error":"no such field"}`, nil
			}
			b, _ := json.Marshal(map[string]any{"query": c.Gold, "explanation": "gold"})
			return string(b), nil
		}
	}
	return `{"error":"unknown"}`, nil
}

// equivalent compares what the question asked for: the selected fields, the
// filters, segments, sort and limit. Order of measures, dimensions and
// filters does not matter. A gold query without a limit accepts any limit.
func equivalent(got, gold *semantic.Query) bool {
	norm := func(q *semantic.Query) string {
		type nq struct {
			M, D, F, S []string
			Sort       string
			Limit      int64
		}
		n := nq{}
		n.M = append(n.M, q.Measures...)
		for _, d := range q.Dimensions {
			n.D = append(n.D, d.Field+"@"+string(d.Grain))
		}
		for _, f := range q.Filters {
			b, _ := json.Marshal(f)
			n.F = append(n.F, string(b))
		}
		n.S = append(n.S, q.Segments...)
		b, _ := json.Marshal(q.Sort)
		n.Sort = string(b)
		for _, s := range [][]string{n.M, n.D, n.F, n.S} {
			sortStrings(s)
		}
		if gold.Limit != 0 {
			n.Limit = q.Limit
		}
		out, _ := json.Marshal(n)
		return string(out)
	}
	return norm(got) == norm(gold)
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func loadBenchmark(t *testing.T) benchmarkFile {
	t.Helper()
	raw, err := os.ReadFile("testdata/benchmark.json")
	if err != nil {
		t.Fatal(err)
	}
	var b benchmarkFile
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func runBenchmark(t *testing.T, p ai.Provider, b benchmarkFile) (pass int) {
	t.Helper()
	a := &ai.Assistant{Provider: p, Audit: audit.Nop{}, Now: func() time.Time { return time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC) }}
	for _, c := range b.Cases {
		ans, err := a.Ask(context.Background(), actor, c.Q, catalog())
		ok := false
		switch {
		case c.Unanswerable:
			ok = errors.Is(err, ai.ErrUnanswerable)
		case err == nil:
			ok = equivalent(ans.Query, c.Gold)
		}
		if ok {
			pass++
		} else {
			t.Logf("FAIL %q: err=%v", c.Q, err)
		}
	}
	return pass
}

// TestBenchmarkGold checks the benchmark itself: a model that answers every
// question with its gold query passes, so every gold query is accepted by the
// validator and the scoring is consistent.
func TestBenchmarkGold(t *testing.T) {
	b := loadBenchmark(t)
	if got := runBenchmark(t, scripted{b}, b); got != len(b.Cases) {
		t.Fatalf("gold passes %d of %d", got, len(b.Cases))
	}
}

// TestBenchmarkLiveModel scores a real model on the benchmark. It is skipped
// unless KPIVIA_AI_EVAL_URL and KPIVIA_AI_EVAL_MODEL are set (and optionally
// KPIVIA_AI_EVAL_API_KEY), so CI never calls a provider. KPIVIA_AI_EVAL_MIN
// is the least number of passing cases (default: 80% of the cases).
func TestBenchmarkLiveModel(t *testing.T) {
	url, model := os.Getenv("KPIVIA_AI_EVAL_URL"), os.Getenv("KPIVIA_AI_EVAL_MODEL")
	if url == "" || model == "" {
		t.Skip("set KPIVIA_AI_EVAL_URL and KPIVIA_AI_EVAL_MODEL to evaluate a model")
	}
	p, err := ai.NewOpenAICompatible(url, model, os.Getenv("KPIVIA_AI_EVAL_API_KEY"), 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	b := loadBenchmark(t)
	got := runBenchmark(t, p, b)
	t.Logf("%s passes %d of %d benchmark questions", p.Name(), got, len(b.Cases))
	if got*5 < len(b.Cases)*4 {
		t.Errorf("below 80%%")
	}
}
