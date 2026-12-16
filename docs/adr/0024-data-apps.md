# ADR-0024: Data apps with actions, approvals and webhooks

- Status: Accepted
- Date: 2026-12-16

## Context

Issue #159 closes the write-back epic (#160): composable pages that combine
tables, forms and charts with actions (submit, approve, reject, comment,
assign), role-based visibility, an optional approval flow with an audit trail
that cannot be altered, and outbound webhooks. It builds on input tables
(ADR-0021) and dashboard cards (ADR-0023) and must not weaken ADR-0007's
row and column policies or the SSRF protection of the delivery stream.

## Decision

- **An app is a versioned content item of kind `app`** (ADR-0009): pages,
  cards, actions, approval settings and webhooks, stored as a definition with
  the usual versions, restore, diff and per-item grants. The definition holds
  no data and no secrets.
- **Cards are the dashboard cards** (question, text, input form, editable
  table) plus a `requests` card. Pages are dashboard tabs.
- **Visibility is presentation, never authorisation.** `visibleTo` lists (built
  in roles) hide pages, cards and actions in the interface. Every read and
  write is still authorised on the server against the caller's own
  permissions, grants and data policies; an app grants nothing.
- **Approval requests point at a row of one input table.** Submitting creates
  a request in state `pending`; approve and reject are allowed only to people
  with an approver role named by the app and write access to the table, and
  never to the person who submitted it (four eyes). Comment and assign are
  open to anyone who can see the request.
- **The trail is append-only.** Every action adds a row to
  `app_request_events`; a database trigger refuses UPDATE and DELETE, and each
  event also goes to the hash-chained audit log. Events hold ids, the action,
  the actor id and a bounded comment, never row values. A comment is user
  text and is erased or pseudonymised through the input-table erasure path.
- **Webhooks fire after the event is recorded**, through the delivery router,
  so the existing egress policy applies: https only, private ranges and cloud
  metadata blocked unless the administrator allows them, vetted addresses
  dialled, redirects not followed. Payloads carry ids and the action, never
  row data. They are signed with a per-webhook secret kept encrypted
  (`internal/crypto`) and settable but never readable through the API.
  Failures are retried with the delivery stream's backoff and recorded; they
  never roll back the action.

## Consequences

- Charts of entered data still wait for input tables in the semantic layer
  (ADR-0023).
- Approval is per app and per input table; multi-step or conditional flows
  are out of scope.
- Delivering a webhook is at least once; receivers dedupe on the event id.
