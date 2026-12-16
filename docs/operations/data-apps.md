# Data apps

A data app is a set of pages that combine charts, tables, input forms and
editable input tables (see [input tables](input-tables.md)) with **actions**:
people submit a row for approval, approvers approve or reject it, anyone the
app allows can comment or assign it. Apps are versioned content items like
dashboards, with the same history, restore, diff and sharing. Design:
ADR-0024.

## Definition

An app is created with `POST /api/v1/data-apps` and a definition with:

- `pages` and `cards`: cards are dashboard cards (`question`, `text`,
  `input_form`, `input_table`) plus `requests`, which lists the approval
  requests. A card's `tab` is the id of its page.
- `visibleTo`: roles (`viewer`, `analyst`, `editor`, `admin`, `auditor`) a
  page, card or action is shown to. Empty means everyone who can open the app.
  This narrows the interface and the actions the API accepts; it never grants
  access. Reads and writes always pass the caller's own permissions, the
  grants on the input table and the data policies of ADR-0007.
- `actions`: `submit`, `approve`, `reject`, `comment` and `assign`, each with a
  label, an optional `requireComment` and the webhooks it triggers.
- `approval`: the input table whose rows are approved and the roles that may
  approve or reject.
- `webhooks`: https URLs without credentials.

## Approval flow

1. Someone with edit access to the table and a visible row submits it. A row
   has at most one open request.
2. An approver (a role listed in `approval.approverRoles`) approves or
   rejects. The person who submitted a request can never decide it.
3. Everyone the app allows can comment; assigning hands the request to a user.
4. Every action is appended to the request's trail
   (`GET .../requests/{id}/events`) and to the audit log (`app.request.*`,
   including refusals). The trail cannot be changed or deleted, not even by
   an administrator through the API; the database refuses it.

Comments are free text and stay with the trail as evidence. Do not put
personal data in them. The trail and the audit log hold ids and the action,
never row values.

## Webhooks

When an action succeeds, its webhooks are queued in the same transaction and a
worker sends them with exponential backoff (at most 8 attempts). The request
body is `{id, event, subject, text, link}`; `event` is `app.request.<action>`
and `id` is unique per delivery, so receivers can discard duplicates. Bodies
hold ids only, no row data and no comments.

Webhooks use the delivery stream's egress policy (see
[delivery](delivery.md)): https only, private ranges, loopback and cloud
metadata addresses are refused unless an administrator lists them in
`KPIVIA_DELIVERY_EGRESS_ALLOW` (metadata addresses are never allowed),
redirects are not followed and a refused destination is given up at once. A
webhook can be signed, see below.

### Signing

Managers of the app (`manage` grant) create a signing secret per webhook:

```
PUT /api/v1/data-apps/{appId}/webhooks/{webhookId}/secret   -> {"secret": "whsec_..."}
DELETE /api/v1/data-apps/{appId}/webhooks/{webhookId}/secret
GET /api/v1/data-apps/{appId}/webhooks                       -> which webhooks are signed
```

The secret is shown once; Kpivia stores it encrypted and cannot show it again,
so rotate it if it is lost. From then on every delivery carries
`X-Kpivia-Signature: t=<unix>,v1=<hex>` (HMAC-SHA256 of `<t>.<body>`, the same
scheme as other webhooks, see [delivery](delivery.md)); reject requests with
an old `t`. A signed webhook is never sent unsigned. This needs the
encryption keys (`KPIVIA_ENCRYPTION_KEYS`).

## Permissions

Requests use `content.read` plus the checks above: view on the app, the roles
of the definition, and the caller's access to the input table. Creating and
editing apps uses the content permissions (`content.create`, grants on the
app).

## In the web app

**Apps** in the sidebar lists the apps you may open. An app shows its pages
as tabs, only those your role may see. A `requests` card holds the approval
inbox: submit a row, approve, reject, comment or assign, and open the trail of
each request. **Webhooks** (for managers of an app with webhooks) creates, replaces or removes signing secrets; a new secret is shown once. **Edit definition** edits the stored JSON (needs edit access to
the app; the server validates it). A visual builder is a later step.

Signing secrets of deleted apps are removed by a daily cleanup.
