# ADR-0038: AI: explain results and summarise documents

- Status: Accepted
- Date: 2026-12-18

## Context

ADR-0030 deliberately sends no data rows to the language model and says that a feature that needs rows must have its own switch, off by default, and sample only through the person's own policies. Issue #490 asks for explaining a result and summarising a dashboard.

## Decision

- **A separate switch**, `KPIVIA_AI_SHARE_DATA`, default false, valid only when the assistant is on. While it is off `POST /api/v1/ai/explain` answers 404 and the app hides the button. The status endpoint reports `dataSharing` so the app can tell.
- **The server fetches the rows, not the browser.** The request holds queries (title and semantic query, at most 12). Each query is rebuilt against the assistant's catalogue, which refuses fields that are hidden, deprecated, tagged as personal data or on a data source the person cannot view, then run through the normal query path as the person, so data source grants, row and column policies (ADR-0007), the cache and the query audit apply. A caller cannot make the server send rows that they could not read themselves, nor inject rows.
- **Bounded.** At most 50 rows per query, 120 characters per cell, cell and title text flattened to one line so data cannot break the prompt layout. The prompt tells the model to treat table text as data.
- **Audited, fail closed.** `ai.explain.prompt` records titles, column count and row count, not values (the data is already in the source and the audit log must not become a second copy); `ai.explain.response` records the reply. If the first cannot be written the provider is not called, if the second cannot be written the person gets no answer.
- **Model output is shown as text and marked unverified.** It is never executed or parsed.
- SQL queries of a document are skipped: they cannot be checked against the catalogue.

## Alternatives considered

- *Browser sends the rows.* Bypasses the policy path and lets any caller feed arbitrary text to the provider under Kpivia's name.
- *Extend the existing switch.* Turning the query assistant on would silently start sending data.
- *Audit the rows.* Duplicates data under different retention and access rules.

## Consequences

Summaries cost a query run per item and one provider call. Quality depends on the model. Personal data that is not tagged `pii` can still reach the provider, which is why the switch is separate and the dialog names the recipient.
