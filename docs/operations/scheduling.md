# Scheduled reports

A report subscription evaluates a saved question on a cron schedule and
delivers it by email, Slack, Microsoft Teams or a signed webhook. Delivery
channels, SSRF protection and webhook signatures are described in
[delivery.md](delivery.md).

## Running it

Subscriptions run in processes with the worker role (`KPIVIA_ROLES` containing
`worker`). A River periodic job looks for due subscriptions every minute,
advances `next_run_at` and enqueues one run job per subscription. Job arguments
contain only a run ID. A server that was down runs a missed subscription once,
not once per missed occurrence. Run jobs retry up to four times; a retry does
not send again to recipients that already received the report.

Schedules are five-field cron expressions evaluated in an IANA time zone (so
daylight saving time is followed). Runs must be at least five minutes apart.

## Who receives data

Every recipient gets what they could open themselves. For each recipient the
run evaluates the question with that recipient as the subject:

| Recipient | Evaluated as | Without access |
|---|---|---|
| A Kpivia user | that user | skipped (`no_access`), nothing is sent |
| An email address of an active account | that account | skipped (`no_access`) |
| An email address without an account, or a Slack/Teams/webhook channel | nobody | a notice with a link, no data and no file |
| The same, with *send as owner* | the subscription owner | skipped if the owner lost access |

A recipient needs `content.read`, view access on the question and on its data
source, and `export.download` when a file is attached. Disabled users are
skipped. Run history shows a short reason per recipient, never data.

**Send as owner** lets people without an account (an external email address or
a channel) receive data the owner may see. It is off by default, needs
`KPIVIA_SCHEDULE_SEND_AS_OWNER=true` and the `schedules.admin` permission to
turn on for a subscription, and is audited (`schedule.create` and
`schedule.update` record `send_as_owner`; every send is a `report.send` event).
Leave it off unless the audience of the channel is meant to see everything the
owner sees.

## Permissions

| Permission | Built-in roles | Allows |
|---|---|---|
| `schedules.manage` | Analyst, Editor, Admin | create and manage your own subscriptions |
| `schedules.admin` | Admin | see and change everyone's subscriptions, manage delivery channels, enable send-as-owner |

## Attachments

CSV and XLSX are supported. Text cells that start with `=`, `+`, `-` or `@` are
neutralised in CSV. Results over `KPIVIA_DELIVERY_MAX_ATTACHMENT_MB` are not
attached; the message links to the report instead. A run reads at most 100 000
rows. PDF and PNG need the renderer sidecar of the dashboard export work and
are not available yet.

Semantic questions are skipped (`unsupported`) until the semantic query
endpoint lands; SQL questions work today.

## Audit events

`schedule.create`, `schedule.update`, `schedule.delete`, `schedule.run`
(manual), `report.send` (per recipient, with status and reason, never data or
addresses) and `delivery.channel.create|update|delete`.

## Troubleshooting

- Nothing is sent: check that a worker process runs and that `next_run_at` of
  the subscription is in the future (`GET /api/v1/subscriptions`).
- `unavailable` in the run history: the email channel is not configured
  (`KPIVIA_SMTP_*`) or the destination is blocked by the egress policy.
- `delivery_failed`: the endpoint answered with an error; the run retries.
