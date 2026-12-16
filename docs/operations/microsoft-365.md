# Microsoft 365 embedding (SharePoint and Teams)

Kpivia dashboards can run inside SharePoint pages and Teams tabs, with every viewer seeing only the data their own Kpivia account is allowed to see. The design is in [ADR-0022](../adr/0022-microsoft-365-embedding.md). This page is for the administrator of a Kpivia instance and for the Microsoft 365 tenant administrator.

Embedding is off until you configure it. Nothing on this page weakens the security headers of the rest of the application.

## Allow Microsoft 365 to frame Kpivia

Kpivia refuses to be framed by any site (`Content-Security-Policy: frame-ancestors 'none'` and `X-Frame-Options: DENY`). Only the pages under `/embed/` can be framed, and only by the origins you list in `KPIVIA_EMBED_FRAME_ANCESTORS`:

```sh
KPIVIA_EMBED_FRAME_ANCESTORS="teams,office,https://contoso.sharepoint.com"
```

| Value                            | Meaning                                                                                                                                                                                      |
| -------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `https://contoso.sharepoint.com` | One origin: the SharePoint tenant that hosts the web part. SharePoint is tenant specific, so list your own tenant (and `https://contoso-my.sharepoint.com` if you use it on personal sites). |
| `teams`                          | Preset: `teams.microsoft.com`, `*.teams.microsoft.com`, `teams.cloud.microsoft` and `*.teams.cloud.microsoft`.                                                                               |
| `office`                         | Preset: `*.office.com`, `*.microsoft365.com`, `outlook.office365.com`, `outlook.cloud.microsoft` and `m365.cloud.microsoft` (the Microsoft 365 app, Outlook and Teams hosted in them).       |
| `https://*.sharepoint.com`       | A wildcard for exactly one leading label, with at least two labels after it. Prefer your own tenant over a wildcard.                                                                         |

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

## Who the viewer is: Entra ID single sign-on pass-through

An embedded page does not ask people to sign in again. The host (Teams or the SharePoint web part) gets a Microsoft Entra ID access token for Kpivia's API and the embedded page exchanges it at `POST /api/v1/embed/microsoft/session` for a short-lived Kpivia session of that person. Because the session belongs to a real Kpivia user, their roles, groups, user attributes and row and column policies apply exactly as in the Kpivia web app; two people looking at the same embedded dashboard see their own rows.

### Set it up

1. **Enable an OpenID Connect provider for the tenant** under _Settings → Single sign-on_ (see [Sign-in](authentication.md#single-sign-on-oidc)). The issuer is `https://login.microsoftonline.com/<tenant-id>/v2.0`. The enabled providers are the tenants that may sign people in to embeds: a token from any other tenant is refused. The provider's just-in-time provisioning, default role, group mappings and "require verified email" settings apply to embeds too.
2. **Register an app in Entra ID** (or reuse the one of the sign-in provider) that represents Kpivia's API:
   - _Expose an API_: set the Application ID URI, for example `api://bi.example.com/<client-id>`, and add a delegated scope named `access_as_user` ("Access Kpivia as the signed-in user", admins and users can consent).
   - _Manifest_: set `accessTokenAcceptedVersion` to `2`. Kpivia accepts only v2.0 tokens.
   - _Authorized client applications_ (for Teams): add the Teams client IDs `1fec8e78-bce4-4aaf-ab1b-5451cc387264` (Teams desktop and mobile) and `5e3ce6c0-2b1f-4285-8d4b-75ee78787346` (Teams web), each authorised for the `access_as_user` scope. For SharePoint, grant the web part's API permission in the SharePoint admin center (_Advanced → API access_).
   - _Token configuration_ (optional): add the optional claim `xms_edov` (email domain owner verified) and `email` to access tokens, and a groups claim (security groups, as group IDs) if you want to map groups to roles.
3. **Tell Kpivia the audience**:

   ```sh
   KPIVIA_EMBED_MICROSOFT_AUDIENCES="api://bi.example.com/<client-id>,<client-id>"
   KPIVIA_EMBED_MICROSOFT_SCOPE=access_as_user   # default
   ```

   Kpivia refuses to start with an audience but without `KPIVIA_EMBED_FRAME_ANCESTORS`.

4. **Give embed viewers the permissions to read and query.** The built-in _Viewer_ role can open dashboards but cannot run the queries behind them. Give the people (or the Entra groups mapped to roles) a role that has `content.read` and `query.builder` (the built-in _Analyst_ role has both), ideally a dedicated read-only role without `content.create`.

### What Kpivia checks

Every token is checked for: signature against the tenant's published keys; issuer equal to an enabled provider; `tid` equal to the tenant in the issuer; audience in `KPIVIA_EMBED_MICROSOFT_AUDIENCES`; `ver` 2.0; not expired and not before; a delegated user token (`oid` present, `scp` contains the scope, not an app-only token). Any failure is a plain 401 for the caller; the audit log records `auth.embed.session.failed` with a reason such as `audience` or `tenant` (never the token).

The person is found by their Entra object ID (stored as `entra:<tenant>:<object id>`). The first time:

- an existing account is linked when the token's email matches **and** Entra marks the domain as verified (`xms_edov`), or the account was provisioned for this provider by [SCIM](scim.md);
- otherwise a new user is created if the provider has just-in-time provisioning on, with the provider's default role;
- otherwise the token is refused. Nobody becomes an administrator this way.

Group mappings are applied from the token's `groups` claim on every exchange, like at sign-in. A token without a `groups` claim, or one that only references the groups (Entra does this for people in more than about 200 groups: the "overage" case), leaves the person's roles unchanged; use the Entra option to emit only groups assigned to the application to stay below the limit.

### The session

The embed session is a bearer token that lives at most 15 minutes, or as long as the Entra token if that is shorter, and is held in memory by the embedded page, which asks the host for a new Entra token before it expires. It can only read dashboards and run their queries (`content.read`, `query.builder`, `query.sql`), whatever else the person's roles allow; it cannot create or change anything, create API tokens or reach administration. It stops working when the account is disabled. Sessions do not appear in the person's API token list. Kpivia's MFA policy applies to sign-ins to Kpivia, not to embed sessions; enforce MFA for the Kpivia app registration with Conditional Access in Entra.

## Embed addresses

Embedded pages live under `/embed/` and carry no secrets in their address. They work only inside an allowed host (see above).

| Address                  | Shows                                                                                 |
| ------------------------ | ------------------------------------------------------------------------------------- |
| `/embed/dashboards/<id>` | A dashboard, read-only: no editing, sharing or deleting, whatever the person's roles. |
| `/embed/questions/<id>`  | One question or KPI tile filling the frame.                                           |
| `/embed/home`            | The dashboards the person can open (the Teams personal tab).                          |
| `/embed/teams/configure` | The configuration page of the Teams channel tab.                                      |

Search parameters: `host=teams` for Teams tabs; `hostOrigin=https://contoso.sharepoint.com` for other hosts (it must be on the `KPIVIA_EMBED_FRAME_ANCESTORS` list, and the page only ever writes to that origin); `title=false` hides the dashboard title; `tab=<tab id>` opens a tab; `filters={"region":"EU"}` sets initial filter values by filter id (viewers can still change them; they are not a security boundary, row and column policies are).

The page follows the host's theme (light, dark, high contrast shows as dark) and language. Messages between a SharePoint host and the page are accepted only from the host window at the allow-listed origin and only in the documented formats; the Entra token never appears in an address.

## Teams

The Teams app has a personal tab (the person's dashboards, `/embed/home`) and a channel or group chat tab that shows one dashboard (`/embed/dashboards/<id>`). Everyone in the channel sees the same dashboard, each with their own data.

1. Finish the Entra setup above, including the Teams client IDs as authorised client applications, and set `KPIVIA_EMBED_FRAME_ANCESTORS` to include `teams` (add `office` if people use Teams inside the Microsoft 365 app or Outlook).
2. Build the package for your server (Node 22, no other tools):

   ```sh
   node integrations/teams/scripts/build.mjs \
     --url https://bi.example.com \
     --app-id "$(uuidgen)" \
     --client-id <Application (client) ID of the Entra app registration> \
     --developer "Contoso IT" --privacy-url https://contoso.com/privacy --terms-url https://contoso.com/terms \
     --out kpivia-teams.zip
   ```

   The script fills the manifest, checks Teams' upload rules (domains, the `api://<host>/<client id>` resource, icon sizes) and fails with a list of problems instead of producing a package Teams would refuse.

3. Approve and distribute it in the Teams admin center: _Teams apps → Manage apps → Upload new app_, upload `kpivia-teams.zip`, then publish it, optionally restricting who can use it with an app permission policy and, if you want it pinned, a setup policy. Users can also upload it themselves under _Apps → Manage your apps_ when the tenant allows custom apps.
4. To show a dashboard in a channel: _+ → Kpivia → pick the dashboard → Save_.

Silent sign-in: Teams hands the tab an Entra token for `api://<host>/<client id>` without a prompt when the person has signed in to Teams and the Teams client IDs are authorised on the app registration. If Entra needs consent, an administrator grants it once for the tenant on the app registration (_API permissions → Grant admin consent_).

## SharePoint

The web part shows a dashboard, a question or a KPI tile on any SharePoint page (and in Teams tabs that host SharePoint pages). It is an `<iframe>` of the Kpivia `/embed/` page; the web part asks SharePoint for an Entra token for your Kpivia API and passes it to the frame, so each reader sees their own data under the same row and column policies as in Kpivia.

1. Finish the Entra setup above. In _Expose an API → Authorized client applications_ also add the **SharePoint Online Client Extensibility Web Application Principal** (client ID `08e18876-6177-487e-b8b5-cf950c1e598c`) with the `access_as_user` scope, or have a SharePoint administrator approve the API request instead. The package itself requests no API permissions and holds no tenant addresses or secrets.
2. Add `https://<tenant>.sharepoint.com` to `KPIVIA_EMBED_FRAME_ANCESTORS` (or use the `office` preset) and restart.
3. Get `kpivia.sppkg` from the release assets of the Kpivia version you run (or build it, see `integrations/sharepoint/README.md`).
4. Upload it to the tenant App Catalog (_SharePoint admin center → More features → Apps → Open → Apps for SharePoint_) and choose _Deploy_. Leave "Make this solution available to all sites" on, or add it per site.
5. Edit a page, add the **Kpivia** web part and open its property pane: Kpivia address (`https://bi.example.com`), API resource (`api://bi.example.com/<client id>`), content type, dashboard or question (address or ID), optional filter values as JSON, theme and height.

Filter values in the property pane are visible to everyone who can edit the page; they narrow what is shown, they never widen access.

## Manual test plan

Real tenant behaviour cannot be tested in CI. After setting up, check:

| #   | Do                                                                                                        | Expect                                                                                                                                              |
| --- | --------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `curl -sI https://<host>/embed/home` and `https://<host>/login`                                           | `/embed/home` lists your hosts in `frame-ancestors` and has no `X-Frame-Options`; `/login` has `frame-ancestors 'none'` and `X-Frame-Options: DENY` |
| 2   | Open `https://<host>/embed/home` directly in a browser tab                                                | A message that the page must be opened from Teams or SharePoint; no data                                                                            |
| 3   | Upload the Teams app, open the personal tab as a person who has a Kpivia account                          | The dashboard list appears without a sign-in prompt                                                                                                 |
| 4   | Add a channel tab with a dashboard that has row policies, open it as two people with different attributes | Each sees only their own rows; the audit log shows `auth.embed.session.create` for each                                                             |
| 5   | Open the tab as someone with no Kpivia account (provider without just-in-time provisioning)               | "Kpivia did not accept your Microsoft sign-in"; audit event `auth.embed.session.failed` with reason `no_account`                                    |
| 6   | Switch Teams to dark mode and to Swedish                                                                  | The tab follows both without a reload                                                                                                               |
| 7   | Leave the tab open for 20 minutes, then click a filter                                                    | Data still loads: the session was renewed in the background                                                                                         |
| 8   | Disable the person in Kpivia, reload the tab                                                              | The tab shows the sign-in error; their old session no longer works                                                                                  |
| 9   | Remove the Teams hosts from `KPIVIA_EMBED_FRAME_ANCESTORS`, restart, reload the tab                       | Teams shows a blocked frame; nothing is rendered                                                                                                    |
| 10  | In the browser dev tools of the tab, look at cookies and storage for the Kpivia origin                    | No Kpivia cookie is set or sent by the embed; no token in storage or in any address                                                                 |

SharePoint (after the steps above):

| #   | Do                                                                           | Expect                                                   |
| --- | ---------------------------------------------------------------------------- | -------------------------------------------------------- |
| 11  | Upload `kpivia.sppkg` to the App Catalog and add the web part to a page      | The web part shows in the toolbox with its property pane |
| 12  | Set address, API resource and a dashboard, publish, open as a Kpivia user    | The dashboard shows without a sign-in prompt             |
| 13  | Open the page as two people with different row policy attributes             | Each sees only their own rows                            |
| 14  | Set a wrong API resource                                                     | A readable error in the frame, no data                   |
| 15  | Switch the SharePoint site theme to dark                                     | The embedded page follows it                             |
| 16  | Edit the page, change the address to a server not in the frame ancestor list | The browser blocks the frame; nothing is rendered        |
