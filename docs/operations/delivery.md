# Report and alert delivery

Kpivia can deliver scheduled reports and alert notifications by email, Slack,
Microsoft Teams and signed webhooks (`internal/delivery`).

## Configuration

| Variable                            | Default | Meaning                                                                                                                |
| ----------------------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_SMTP_*`                     | unset   | Email needs `KPIVIA_SMTP_HOST` and `KPIVIA_SMTP_FROM` (TLS by default). Without them the email channel is unavailable. |
| `KPIVIA_PUBLIC_URL`                 | unset   | Used for links back to Kpivia in messages.                                                                             |
| `KPIVIA_DELIVERY_EGRESS_ALLOW`      | unset   | CIDRs or IPs that Slack, Teams and webhook deliveries may reach although they are private.                             |
| `KPIVIA_DELIVERY_MAX_ATTACHMENT_MB` | `10`    | Largest attachment; bigger results are sent as a link.                                                                 |

## Egress protection (SSRF)

Targets are https URLs chosen by users. Kpivia resolves the host when it
connects and refuses loopback, private (RFC 1918, CGNAT, unique local),
link-local and cloud metadata addresses. Link-local and metadata addresses
stay refused even if listed in `KPIVIA_DELIVERY_EGRESS_ALLOW`. Redirects are
not followed and proxy environment variables are ignored, so the policy cannot
be bypassed through a redirect or a proxy. Run Kpivia's worker processes
behind a network policy that also limits egress (see the hardening guide).

To post to an internal receiver (for example a self-hosted Mattermost), add its
address to `KPIVIA_DELIVERY_EGRESS_ALLOW`.

## Webhook signatures

Each webhook request carries `X-Kpivia-Signature: t=<unix>,v1=<hex>`. `v1` is
the hex HMAC-SHA256 of `"<t>." + body` keyed with the channel secret. Reject
requests whose timestamp is far from the current time, and compare signatures
in constant time. The JSON body has `id` (stable across retries), `event`,
`subject`, `text`, `link` and `attachments` (name, content type, base64 data).
