# SCIM provisioning (Entra ID and other identity providers)

Kpivia implements the server side of SCIM 2.0 ([RFC 7643](https://www.rfc-editor.org/rfc/rfc7643), [RFC 7644](https://www.rfc-editor.org/rfc/rfc7644)) at `/scim/v2`, so that an identity provider can create people and groups, keep them up to date and, above all, switch them off when they leave. People sign in with single sign-on ([OpenID Connect](authentication.md#single-sign-on-oidc)); SCIM never creates passwords. The design is in [ADR-0019](../adr/0019-scim-provisioning.md).

## What it does

| The identity provider...                                                                                                        | Kpivia...                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| ------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| creates a user                                                                                                                  | creates an active person without a password and without any role. The email address is the `userName`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| sets `active` to false (Entra sends `"False"` for people removed from the app or disabled in the directory) or deletes the user | disables the person at once: sessions end, API tokens are revoked, the person cannot sign in. Nothing is deleted, the audit trail stays, and the person can be re-activated. SCIM re-activates only people that SCIM deactivated: a person an administrator disabled in Kpivia (**Admin, Users**) stays disabled when the identity provider sends `active: true`; the answer is a normal `200` with `active: false` (an error would make Entra retry forever) and the attempt is audited as `scim.user.enable_refused`. Re-enable them in Kpivia, which also lets SCIM manage their state again |
| changes name, email or `externalId`                                                                                             | updates the person                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| creates, renames or deletes a group, adds or removes members                                                                    | does the same to a Kpivia group, effective immediately. The group has no role until an administrator gives it one in **Admin, Roles**                                                                                                                                                                                                                                                                                                                                                                                                                                                           |

What it does not do:

- It never assigns roles. Roles come from groups that an administrator gave a role, and from the provider's group-to-role mappings at sign-in.
- It never touches service accounts, groups made in Kpivia, or the last active administrator.
- It does not adopt people who hold administrative permissions and were not provisioned by SCIM, and does not rename them, so that the SCIM token cannot be used to take over an administrator's account.
- It does not put anyone into a group that carries administrative permissions unless an administrator enabled that (**Allow adding people to groups with administrative roles**).

## Set up in Kpivia

1. Set `KPIVIA_PUBLIC_URL` and make Kpivia reachable over HTTPS from the identity provider (Entra ID calls from the internet; there is no on-premises variant of this guide). Configure [single sign-on](authentication.md#single-sign-on-oidc) with your provider first.
2. Open **Admin, SCIM provisioning**.
3. Choose the **single sign-on provider** that belongs to the directory. This is what lets provisioned people sign in: Entra ID never marks email addresses as verified, so Kpivia only links a sign-in to a person SCIM created when SCIM is bound to that provider. Without it, those sign-ins fail with "email not verified".
4. Tick **Enable SCIM provisioning** and save.
5. Choose how long the token is valid (1 to 730 days, default 365), click **Generate token** and copy it. It is shown once; Kpivia stores only a SHA-256 hash. **Rotate** replaces it (the old one stops working immediately, and the new one gets the lifetime you chose), **Revoke** removes it.
6. Note the **SCIM base URL**, `<KPIVIA_PUBLIC_URL>/scim/v2`.

The token expires: the page shows the date and warns when fewer than 14 days remain. Rotate it and paste the new token into the identity provider before then. An expired token is answered with `401` (the identity provider's connection test fails) and audited as `scim.token.expired`, at most once an hour. Tokens that existed before this limit got 365 days from the upgrade.

The token works for `/scim/v2` only. Browser sessions and API tokens do not work there, and the SCIM token does not work on the API. Its use is audited as `scim.token.use` at most once an hour, and everything it changes is audited with the token as the actor.

## Set up in Microsoft Entra ID

1. In the Entra admin centre open **Enterprise applications, New application, Create your own application**, choose _Integrate any other application you don't find in the gallery (Non-gallery)_ and name it (for example "Kpivia"). You can reuse the application that you use for single sign-on.
2. Under **Provisioning, Get started** set **Provisioning Mode** to **Automatic**.
3. Under **Admin Credentials** enter
   - **Tenant URL**: the SCIM base URL, for example `https://bi.example.com/scim/v2`
   - **Secret Token**: the token from Kpivia

   and click **Test Connection**. Kpivia answers `GET /Users?filter=userName eq "..."`, which proves the URL and the token.

4. Under **Mappings, Provision Microsoft Entra ID Users** keep these attributes and delete the rest (Kpivia ignores what it does not know, but fewer mappings are faster):

   | Entra ID attribute                                            | Kpivia (SCIM) attribute             | Matching                                |
   | ------------------------------------------------------------- | ----------------------------------- | --------------------------------------- |
   | `userPrincipalName` (or `mail`)                               | `userName`                          | **Matching precedence 1**               |
   | `Switch([IsSoftDeleted], , "False", "True", "True", "False")` | `active`                            |                                         |
   | `displayName`                                                 | `displayName`                       |                                         |
   | `givenName`, `surname`                                        | `name.givenName`, `name.familyName` | only used when there is no display name |
   | `objectId`                                                    | `externalId`                        |                                         |

   `userName` must be the person's email address, the same address that the identity provider puts in the `email` claim, because that is how a sign-in finds the person. If your users' `userPrincipalName` differs from their `mail`, map `mail` to `userName`. Kpivia stores `userName` lower-cased.

5. Under **Mappings, Provision Microsoft Entra ID Groups** keep `displayName` to `displayName` (**Matching precedence 1**), `members` to `members` and `objectId` to `externalId`. If you do not want groups, set **Enabled** to No.
6. Under **Settings** choose **Scope: Sync only assigned users and groups**, then assign the users and groups that should have access to the application (**Users and groups**). Groups are provisioned with their members. Turn **Provisioning Status** on and save. Use **Provision on demand** to try one user straight away; the automatic cycle runs about every 40 minutes.
7. In Kpivia, give the provisioned groups roles in **Admin, Roles** (assign the role to the group). People are in the group the moment Entra adds them.

People that are unassigned or deleted in Entra ID reach Kpivia as `active: false` (soft delete) and are deactivated. After Entra permanently deletes a user (30 days), Kpivia keeps the deactivated account.

Entra matches existing people by `userName` before it creates anyone, so people who already have a Kpivia account (invited, or created by hand) are adopted by the first update; their roles and content stay.

Entra's optional `?aadOptscim062020` flag on the tenant URL is not needed; Kpivia accepts both PATCH styles.

## What Kpivia accepts

Everything is under `/scim/v2`, with `Content-Type: application/scim+json` (`application/json` is accepted) and `Authorization: Bearer <token>`. Attribute names are case-insensitive.

| Operation | Endpoint                                                                    |
| --------- | --------------------------------------------------------------------------- |
| Discovery | `GET /ServiceProviderConfig`, `/ResourceTypes`, `/Schemas`                  |
| Users     | `GET /Users`, `POST /Users`, `GET`, `PUT`, `PATCH`, `DELETE /Users/{id}`    |
| Groups    | `GET /Groups`, `POST /Groups`, `GET`, `PUT`, `PATCH`, `DELETE /Groups/{id}` |

- Filters: `eq`, `ne`, `co`, `sw`, `ew`, `gt`, `ge`, `lt`, `le`, `pr`, `and`, `or`, `not` and value paths such as `emails[type eq "work"]`. Filtering on `userName`, `externalId` and `id` (users) or `displayName`, `externalId` and `id` (groups) uses the database; any other filter is evaluated over at most 5,000 resources. `userName` and `displayName` compare case-insensitively.
- Paging: `startIndex` (from 1) and `count` (default 100, at most 200; 0 returns only `totalResults`).
- PATCH: `add`, `replace` and `remove`, with or without `path`; `active` as boolean or as the string `"False"`; `members[value eq "<id>"]`; dotted keys such as `name.givenName`. Unknown attributes and extension schemas are ignored.
- `ETag` and `meta.version` are returned, and `If-Match` is honoured (412 when it does not match). Bulk, sorting and password changes are not supported.
- Errors use the SCIM error schema (`urn:ietf:params:scim:api:messages:2.0:Error`) with `scimType`: `uniqueness` (409, userName or externalId or group name taken), `invalidValue`, `invalidFilter`, `invalidSyntax`, `invalidPath`. 401: missing or wrong token. 403: SCIM is disabled, or the change is not allowed (last administrator, administrator accounts, privileged groups). Groups made in Kpivia answer 404.

A quick check from a shell (keep the token out of shell history):

```sh
curl -sS -H "Authorization: Bearer $SCIM_TOKEN" \
  'https://bi.example.com/scim/v2/Users?filter=userName%20eq%20%22ada%40example.com%22'
```

## Troubleshooting

| Symptom                                                                        | Cause                                                                                                                                                                                                                                                                  |
| ------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Entra: "Test Connection" fails with 401                                        | The token is wrong, was rotated or revoked. Generate a new one and paste it again                                                                                                                                                                                      |
| 403 `SCIM provisioning is disabled`                                            | Tick **Enable SCIM provisioning**                                                                                                                                                                                                                                      |
| A provisioned person gets "email not verified" or "no account" when signing in | SCIM is not bound to the sign-in provider (step 3 above), SCIM is disabled, or `userName` differs from the `email` claim                                                                                                                                               |
| A provisioned person signs in and can do nothing                               | They have no role. Give their group a role, or set a default role on the single sign-on provider (granted when the sign-in links to the SCIM person)                                                                                                                   |
| 409 `uniqueness` on a group                                                    | A group with that name exists in Kpivia, made by hand. Rename one of them                                                                                                                                                                                              |
| 403 on adding members                                                          | The group holds administrative permissions. Enable the setting, or give the group a different role                                                                                                                                                                     |
| 403 on deactivating a person                                                   | They are the last active administrator, or an administrator that SCIM did not provision                                                                                                                                                                                |
| Sign-in is refused after a person is re-added                                  | They were deactivated. If SCIM deactivated them, Entra re-sends `active: true` at its next cycle; if an administrator disabled them in Kpivia, SCIM will not re-enable them (look for `scim.user.enable_refused` in the audit log): re-enable them in **Admin, Users** |
| 401 and "The SCIM token has expired"                                           | The token ran out. Generate a new one (rotate) and paste it in the identity provider                                                                                                                                                                                   |

## Security notes

- Treat the SCIM token like a password: whoever holds it can create people and add them to non-privileged groups. Rotate it when people with access to the identity provider's configuration leave.
- Everything SCIM does appears in the [audit log](audit.md): `scim.user.create`, `scim.user.adopt`, `user.update`, `user.disable`, `user.enable`, `group.create`, `group.update`, `group.member.add`, `group.member.remove`, `group.delete` (actor type `api_token`), and `scim.settings.update`, `scim.token.create`, `scim.token.revoke`, `scim.token.use`, `scim.token.expired` (at most hourly) and `scim.user.enable_refused`.
- Disabling SCIM stops provisioning immediately but changes nothing already provisioned.
