# AI query assistant

The assistant turns a question such as "top 5 products by revenue in 2025" into a semantic query that you can run, edit and save like any other. It is **off by default**: nothing is sent anywhere until an administrator enables it. See [ADR-0030](../adr/0030-ai-query-assistant.md) for the design.

## Enable it

| Variable | Default | Meaning |
|---|---|---|
| `KPIVIA_AI_ENABLED` | `false` | Turns the assistant on. |
| `KPIVIA_AI_URL` | | Base URL of an OpenAI-compatible API, up to but not including `/chat/completions`. |
| `KPIVIA_AI_MODEL` | | Model name sent to the provider. |
| `KPIVIA_AI_API_KEY` / `_FILE` | | Bearer token, if the provider needs one. |
| `KPIVIA_AI_SHARE_DATA` | `false` | Also allows [explaining results and summarising documents](#explain-results-and-summarise-documents), which **sends data rows** to the provider. |
| `KPIVIA_AI_TIMEOUT` | `60s` | How long to wait for an answer. |

Self-hosted example (Ollama, nothing leaves your network):

```
KPIVIA_AI_ENABLED=true
KPIVIA_AI_URL=http://ollama:11434/v1
KPIVIA_AI_MODEL=llama3.1:8b
```

An API provider needs `https`. Plain `http` is accepted only for `localhost`, private addresses and single-label hostnames. The server will not start with another URL.

## What is sent

The question the person typed, and the names, labels, descriptions and types of the fields they may query. **Never data rows or values from your databases.** Fields tagged as personal data, hidden and deprecated fields, and models on data sources the person cannot view are not described. Because the question is free text, tell people not to type personal data into it, or use a self-hosted model.

## Explain results and summarise documents

A second, separate switch. With `KPIVIA_AI_SHARE_DATA=true` (and the assistant on) a **Summarise** button appears in the document toolbar. It runs the document's saved semantic queries as the person asking, so data source grants and row and column policies apply exactly as when they open the document, and sends the first **50 rows of each result** (at most 12 queries) to the provider, which replies with a short summary. Queries on hidden, deprecated or personal-data fields are refused, so those columns never leave. SQL queries are skipped. The summary is model output and is shown as unverified. See [ADR-0038](../adr/0038-ai-explain-results.md).

The switch is off by default: nothing about the data goes out until an administrator turns it on, and the dialog names the receiving host and model before the person confirms.

## Audit

Every question writes an `ai.prompt` event before it is sent and an `ai.response` event with the model's reply when it arrives (see [audit](audit.md)). If the audit log is unavailable the question is refused. Summaries write `ai.explain.prompt` (titles, column and row counts, never the values) and `ai.explain.response`, with the same fail-closed rule.

## Safety

The model's reply is checked against the field catalogue and rebuilt as a plain semantic query; anything else is rejected. The assistant never writes SQL and cannot read more than the person already could: the query runs through the normal endpoints with data source grants and row and column policies.

## In the app

When the assistant is on, the document query designer shows an **Ask a question** box above the query. The answer fills in the designer's query and nothing runs until the person runs it, so they can check and edit it first. The box tells people which host and model receive their question and that no data rows are sent. When the assistant is off the box is not shown.

## API

`GET /api/v1/ai/status` (its `dataSharing` field tells the app whether summaries are allowed), `POST /api/v1/ai/question` and `POST /api/v1/ai/explain` (both need `query.builder`; `explain` answers `404` while `KPIVIA_AI_SHARE_DATA` is off). Responses to a question: `404` assistant disabled, `422` the question cannot be answered or the reply was invalid, `502` the provider failed.

## Choosing a model

`go test ./internal/ai -run TestBenchmarkLiveModel -v` with `KPIVIA_AI_EVAL_URL`, `KPIVIA_AI_EVAL_MODEL` and optionally `KPIVIA_AI_EVAL_API_KEY` set scores a model on the benchmark questions in `internal/ai/testdata/benchmark.json` and fails below 80%.
