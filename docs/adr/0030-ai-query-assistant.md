# ADR-0030: AI query assistant: provider, privacy and validation

- Status: Accepted
- Date: 2026-12-17

## Context

Epic #64 adds natural language on top of the semantic layer. A language model is the one component that Kpivia cannot run in-process, may be run by a third party, and produces text that nobody has reviewed. The product promise (secure by default, nothing leaves unless an administrator says so, ADR-0002, `docs/security-compliance.md`) must hold, and a model must not be able to widen what a person can read.

## Decision

**Off, and configured only by the administrator.** `KPIVIA_AI_ENABLED` defaults to false. When it is true, `KPIVIA_AI_URL` and `KPIVIA_AI_MODEL` are required and the server refuses to start with a URL it will not talk to. The provider is any server that speaks the OpenAI chat completions protocol, which covers Ollama, vLLM, llama.cpp, LiteLLM and the OpenAI API; a self-hosted model keeps everything on the network. Plain `http` is accepted only for loopback, private-range and single-label hosts, so an API key never crosses the internet unencrypted; redirects are not followed, so the key cannot be forwarded to another host; errors carry a status class, never the provider's body, which may echo the prompt. The API key is read like other secrets (`KPIVIA_AI_API_KEY` or `_FILE`) and is never logged or returned. `GET /api/v1/ai/status` tells signed-in people whether the assistant is on and which host and model receive their questions.

**What leaves the server.** The person's question and a catalogue of the fields they may query: names, labels and descriptions, data types and time grains. Never a data row, never a value from the database, never a data source name or connection detail. The catalogue leaves out models on data sources the person cannot view, hidden and deprecated fields and every dimension tagged as personal data (`pii`), so the model cannot be told about them or ask for them. This feature sends no rows at all, which is the "data-row sharing off" of #62: a later feature that needs rows (explaining a result) must add its own switch, off by default, and sample only through the person's own policies.

**Audited both ways, fail closed.** Before the provider is called, an `ai.prompt` event records the question and the size of the catalogue; when the reply arrives, an `ai.response` event records the raw reply and the outcome. If the audit log cannot take the first event, the provider is not called; if it cannot take the second, the person gets no answer. The question is user-typed text and may hold personal data; it is stored like other audit details and falls under the audit retention settings.

**The model's output is untrusted.** The assistant never produces or runs SQL. It extracts a JSON object from the reply and builds a new `semantic.Query` from the parts that pass: measures and dimensions that are in the catalogue, grains only on time dimensions, filters with a known operator and the right number of scalar values on catalogue fields, catalogue segments, sorts on selected fields and a limit capped at 1000. Filter groups, parameters, offsets, `distinct` and time zones are dropped or refused; an unknown field fails the whole reply. The query is returned to the client, which runs it through the normal semantic endpoints, so data source grants, row and column policies (ADR-0007) and the query audit apply exactly as if the person had built the query by hand. Questions are limited to 1000 characters and rate limited per person.

**Evaluation.** `internal/ai/testdata/benchmark.json` holds benchmark questions with gold queries over a demo sales model, including questions that must be refused. A unit test proves that every gold query passes validation; `TestBenchmarkLiveModel` scores a real model (`KPIVIA_AI_EVAL_URL`, `_MODEL`, optional `_API_KEY`) and fails below 80%. It is skipped in CI so that no build calls a provider.

## Alternatives considered

- *Let the model write SQL.* Bypasses the semantic layer, row and column policies and the compiler's guarantees (ADR-0003, ADR-0007).
- *Send sample rows so the model can match values.* Leaks data to the provider; values the model needs can come from the person's own question.
- *Per-vendor SDKs.* More code and more dependencies for what the OpenAI-compatible protocol already reaches.
- *Settings in the database.* Environment-only configuration keeps an administrator's decision to send data out in deployment code that is reviewed; a UI toggle can come later with its own audit.

## Consequences

An administrator can enable the assistant in one place and see what it sends; a person can see where their question goes. Quality depends on the model chosen and is measurable with the benchmark. Explaining results and summarising dashboards, which need data, are separate work with their own opt-in.
