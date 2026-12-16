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
  with an approver role named by the app who can still see the table, and
  never to the person who submitted it (four eyes). Submitting needs edit
  access to the table and a readable row. Comment and assign are open to
  anyone the app shows the action to. Each action may also be hidden from
  roles by the app, and then does not exist for them.
- **The trail is append-only.** Every action adds a row to
  `app_request_events`; a database trigger refuses UPDATE, DELETE and TRUNCATE,
  and a request cannot be deleted while its trail exists. Each action also
  goes to the hash-chained audit log, which carries ids only. Events hold ids,
  the action, the actor id and a bounded comment, never row values. A comment
  is free text typed by a person and is kept like the audit log is: it is
  evidence of who decided what, so it is not erased on request; the
  documentation tells people not to put personal data in comments.
- **Webhooks fire after the event is recorded**, through the delivery router,
  so the existing egress policy applies: https only, private ranges and cloud
  metadata blocked unless the administrator allows them, vetted addresses
  dialled, redirects not followed. Payloads carry ids and the action, never
  row data or comments. They are queued in an outbox table in the action's own
  transaction and sent by a worker with exponential backoff, at most 8 times;
  a refused destination (egress policy) is given up at once. Failures never
  roll back the action. Webhooks can be signed: a manager of the app creates a
  per-webhook secret (`PUT /api/v1/data-apps/{id}/webhooks/{webhook}/secret`),
  which is shown once, stored encrypted (`internal/crypto`, bound to the app
  and webhook) and never readable again. Deliveries then carry the
  `X-Kpivia-Signature` header of the delivery stream, and a signed webhook is
  never sent unsigned: if its secret cannot be decrypted the delivery waits
  and is retried. Setting and clearing a secret is audited without the value.

## Consequences

- Charts of entered data still wait for input tables in the semantic layer
  (ADR-0023).
- Approval is per app and per input table; multi-step or conditional flows
  are out of scope.
- Delivering a webhook is at least once; receivers dedupe on the message id.
- The interface to build and edit apps visually is separate from this
  decision; the API and the stored definition are the contract.
