# Microsoft 365 embedding (SharePoint and Teams)

Kpivia dashboards can run inside SharePoint pages and Teams tabs, with every viewer seeing only the data their own Kpivia account is allowed to see. The design is in [ADR-0022](../adr/0022-microsoft-365-embedding.md). This page is for the administrator of a Kpivia instance and for the Microsoft 365 tenant administrator.

Embedding is off until you configure it. Nothing on this page weakens the security headers of the rest of the application.

## Allow Microsoft 365 to frame Kpivia

Kpivia refuses to be framed by any site (`Content-Security-Policy: frame-ancestors 'none'` and `X-Frame-Options: DENY`). Only the pages under `/embed/` can be framed, and only by the origins you list in `KPIVIA_EMBED_FRAME_ANCESTORS`:

```sh
KPIVIA_EMBED_FRAME_ANCESTORS="teams,office,https://contoso.sharepoint.com"
```

| Value | Meaning |
|---|---|
| `https://contoso.sharepoint.com` | One origin: the SharePoint tenant that hosts the web part. SharePoint is tenant specific, so list your own tenant (and `https://contoso-my.sharepoint.com` if you use it on personal sites). |
| `teams` | Preset: `teams.microsoft.com`, `*.teams.microsoft.com`, `teams.cloud.microsoft` and `*.teams.cloud.microsoft`. |
| `office` | Preset: `*.office.com`, `*.microsoft365.com`, `outlook.office365.com`, `outlook.cloud.microsoft` and `m365.cloud.microsoft` (the Microsoft 365 app, Outlook and Teams hosted in them). |
| `https://*.sharepoint.com` | A wildcard for exactly one leading label, with at least two labels after it. Prefer your own tenant over a wildcard. |

Rules, checked at startup (a bad value stops the server with a message naming the setting):

- Only `https://` origins: host, optional port, nothing else. No path, query or credentials.
- No bare `*`, no `*.com`, no `'self'`, `'none'`, `http:` or `data:`.
- Hosts are lower case. At most 50 entries.
- Sovereign clouds (GCC High, DoD, China) use other hosts: list them as origins.

When the setting is empty, nothing may frame Kpivia, `/embed/` included. Every other route, including the API, always sends `frame-ancestors 'none'`. The rest of the policy on `/embed/` is the same strict policy as everywhere: scripts, styles, images, fonts and connections only from Kpivia itself.

Behind a reverse proxy, do not let the proxy add or replace `Content-Security-Policy` or `X-Frame-Options` for `/embed/`; pass Kpivia's headers through. Check with:

```sh
curl -sI https://bi.example.com/embed/ | grep -i -E 'content-security-policy|x-frame-options'
curl -sI https://bi.example.com/login   | grep -i -E 'content-security-policy|x-frame-options'
```

The first shows your origins in `frame-ancestors` and no `X-Frame-Options`; the second must still show `frame-ancestors 'none'` and `X-Frame-Options: DENY`.

## Cookies

Embedded pages use no cookies. Browsers increasingly block or partition cookies in frames, and a cookie that works in a frame is exposed to clickjacking. The embed receives a short-lived access token from the Microsoft 365 host and keeps it in memory. Your normal Kpivia sign-in cookies are unchanged and still `HttpOnly`, `Secure` and `SameSite=Lax`.
