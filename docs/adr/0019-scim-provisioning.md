# ADR-0019: SCIM 2.0 provisioning

- Status: Accepted
- Date: 2026-12-16

## Context

Issue #54 asks for automated provisioning and deprovisioning from identity
providers; the acceptance test is Microsoft Entra ID. ADR-0016 lets people
sign in with OIDC, but accounts still have to be created, and above all
removed, by hand. A person who leaves must lose access when the directory
says so, not when somebody remembers. The SCIM bearer token is a powerful
credential (it can create people and put them into groups), so the design
limits what it can do as much as the protocol allows.

## Decision

- **Hand-written handlers under `/scim/v2`, administration in the OpenAPI
  spec.** The generated strict server cannot carry SCIM: it needs
  `application/scim+json`, attribute names that match case-insensitively,
  PATCH values that are scalars, objects or arrays depending on the path,
  `ETag`/`Location` headers, and the SCIM error schema (RFC 7644 section
  3.12) instead of RFC 9457 problem details. The central permission gate also
  assumes a session principal, while SCIM authenticates with its own token.
  So `internal/scim` serves the protocol itself, mounted next to the API in
  `internal/app`, outside the session and CSRF middleware. Every route goes
  through one `authenticated` wrapper, `Handler.Patterns()` lists them, and
  tests walk that list (the equivalent of the per-operation authorisation test
  of the generated API): no operation exists without the token check. The
  admin endpoints (`/api/v1/settings/scim` and `/token`, tag `scim`,
  permission `settings.manage`) are in `api/openapi.yaml` and generated like
  everything else, so they are covered by the usual permission tests.
- **One dedicated bearer token.** `kps_` plus 256 random bits. Only its SHA-256
  is stored (`scim_settings`), compared in constant time against the hash of
  what the client sent. It is shown once, when an administrator creates or
  rotates it (rotation invalidates the old one at once) and can be revoked.
  Only browser sessions may create it, like API tokens. The token is valid for
  `/scim/v2` only; the API rejects it (it has no `kpv_` prefix) and SCIM
  rejects sessions and API tokens. Use is audited at most hourly
  (`scim.token.use`); the actor of everything SCIM does is the token
  (`api_token`). Failed token attempts are not audited, so that unauthenticated
  traffic cannot fill the audit log, but they are 401s in the access log.
  The token expires (`scim_settings.token_expires_at`): the administrator
  chooses 1 to 730 days when creating or rotating it (default 365; existing
  tokens got 365 days from the migration). A correct but expired token is
  refused with 401 and audited as `scim.token.expired`, at most hourly
  (`token_expiry_audited_at`). The admin API and `/admin/scim` show the expiry
  and warn below 14 days.
- **Off by default.** `scim_settings.enabled` is a runtime setting. With a
  valid token and SCIM disabled the answer is 403; with a wrong token, 401.
- **People: provisioned, never deleted.** `POST /Users` creates an active user
  without a password through `auth.ProvisionExternalUser`, the path JIT
  provisioning uses, so the first-user hook never applies and nobody becomes
  an administrator this way. No roles are assigned by SCIM: roles come from
  group mapping at sign-in (ADR-0016) and from groups that administrators
  gave roles. `userName` is the email address and the unique key; `externalId`
  is kept in `scim_users`. `active=false`, `DELETE`, and any PATCH or PUT that
  sets it disable the user: sessions are deleted, API tokens revoked, pending
  invite and reset links withdrawn, all in the transaction that changes the
  status, and the audit trail stays. `DELETE` is a deactivation, so a person
  can be found and re-activated later (Entra does exactly that when someone
  is restored). Entra's quirks are handled: `active` as boolean or `"False"`,
  `Replace` in any case, path-less value objects with dotted keys,
  `emails[type eq "work"].value`, unknown attributes and extension schemas
  ignored.
- **Who disabled a person.** `users.disabled_by` is `admin` when an administrator
  disabled the person in Kpivia, `scim` when the identity provider did, and NULL
  while the person is not disabled. SCIM `active: true` (PATCH or PUT) on a
  person disabled by an administrator leaves them disabled and returns the
  resource with `active: false` with status 200 (an error would make Entra retry
  forever); the attempt is audited as `scim.user.enable_refused`. Disables by SCIM
  remain re-enableable by SCIM, and an administrator's re-enable clears the
  marker. The migration marks existing disabled people `scim` when their latest
  `user.disable` audit event says `via: scim`, else `admin` (the safe side).
- **Matching people to sign-ins.** SCIM links a person to the identity
  provider by email, because the OIDC `sub` of Entra ID differs from the
  directory object id. Entra does not send `email_verified`, so ADR-0016's rule
  (never link on an unverified address) would leave SCIM users unable to sign
  in. An administrator can bind SCIM to one OIDC provider
  (`scim_settings.provider_id`). When that provider's sign-in finds a user that
  SCIM provisioned (a `scim_users` row) and SCIM is enabled, the provisioning
  counts as the voucher for the address and the sign-in links (audited with
  `via_scim`), and the provider's default role is granted once, like JIT
  provisioning does. Local users that SCIM did not provision are still never
  linked on an unverified address.
- **People SCIM must not touch.** Service accounts do not exist for SCIM (404
  everywhere). A person who holds privileged permissions (users, roles,
  settings, tokens) and was not provisioned by SCIM cannot be adopted by it,
  and a privileged person's email cannot be changed, so that the token
  cannot take over an administrator's account by renaming or linking it. SCIM
  cannot disable the last active administrator (`authz.WithAdminGuard`, which
  holds the role-assignment lock, so two concurrent requests cannot both
  pass); `CountAdminUsers` now counts active administrators only.
- **Groups.** `groups.source` is `local` (made by administrators) or `scim`;
  `external_id` holds the provider's id. SCIM sees and changes only `scim`
  groups; others are 404 (their names still clash with SCIM groups, 409). Members
  must be people. A PATCH or PUT is applied as one membership change in one
  transaction (`authz.ChangeGroupMembers`), with the usual audit events; the
  last-admin guard applies there too. SCIM cannot assign roles, but an
  administrator can give a SCIM group a role, so adding members to a group
  that holds privileged permissions is refused (403) unless the administrator
  allowed it (`allow_admin_groups`). Deleting a group removes it with its
  assignments, like the admin API.
- **Conformance.** `ServiceProviderConfig`, `ResourceTypes`, `Schemas`;
  `filter` with `eq ne co sw ew gt ge lt le pr`, `and`, `or`, `not` and
  value paths (answered by SQL for `eq` on `userName`, `externalId`, `id`,
  `displayName`; otherwise evaluated over at most 5,000 resources); paging with
  `startIndex` and `count` (at most 200); `ETag` and `meta.version`, honouring
  `If-Match`; `201` with `Location`; `409` with `scimType` `uniqueness`;
  PATCH, but no bulk, sort or password changes. The first PATCH or PUT of a
  person who exists in Kpivia (an invited or local user) adopts them (subject
  to the rules above), which is how Entra's "match, then update" works.

## Consequences

- SCIM needs the database and runs on every web-role replica; there is no
  state in memory.
- `givenName` and `familyName` are not stored: they compose the display name
  when no display name is sent. Other attributes are accepted and ignored.
- The token can read the name and email of every person in Kpivia (the
  identity provider has to find existing people before it adopts them), not
  only of those it provisioned; it cannot read service accounts or groups made
  in Kpivia.
- Passwords of SCIM users do not exist; they cannot use the local sign-in.
- Changing a person's email through SCIM changes the address people match on,
  but not their OIDC identity link, which keeps working.
- Admin-made groups cannot be provisioned; give the identity provider's groups
  their own names. An administrator can still edit a SCIM group in the admin
  console, but the next sync overwrites the change.
- Entra ID's provisioning cycle (every 40 minutes) bounds how fast changes
  arrive; deactivation takes effect in Kpivia as soon as the request does.
- SAML is separate work.
