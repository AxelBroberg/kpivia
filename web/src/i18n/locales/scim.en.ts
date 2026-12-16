// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SCIM provisioning administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

export const scimEn = {
  title: 'SCIM provisioning',
  description:
    'Let your identity provider create, update and deactivate people and groups automatically (SCIM 2.0).',
  connection: 'Connection',
  connectionDescription:
    'Give the identity provider the base URL and the token below. People are created without a password and sign in with single sign-on.',
  baseUrl: 'SCIM base URL',
  baseUrlHint: 'Enter this as the tenant URL at the identity provider.',
  noBaseUrl:
    'KPIVIA_PUBLIC_URL is not set on the server, so the base URL is unknown. Set it to the address people use to reach Kpivia; the SCIM base URL is that address followed by /scim/v2.',
  enabled: 'Enable SCIM provisioning',
  enabledHint:
    'Off by default. While it is off the identity provider is refused, whatever its token.',
  provider: 'Single sign-on provider',
  noProvider: 'None',
  providerHint:
    'The provider your SCIM directory belongs to. People it provisions may then sign in through it even though it does not verify email addresses (Microsoft Entra ID never does). Without it, they cannot sign in.',
  adminGroups: 'Allow adding people to groups with administrative roles',
  adminGroupsHint:
    'Off: the identity provider cannot put anyone into a group that carries administrative permissions. Turn on only if you trust everybody who can manage that group at the identity provider.',
  save: 'Save settings',
  saved: 'SCIM settings saved.',
  working: 'Working…',
  cancel: 'Cancel',
  tokenTitle: 'Token',
  tokenDescription:
    'The identity provider sends this token with every request. It works for SCIM only, and Kpivia stores only a hash of it.',
  noToken: 'No token yet. Generate one to connect the identity provider.',
  tokenPrefix: 'Token',
  tokenCreated: 'Created',
  tokenLastUsed: 'Last used',
  tokenNeverUsed: 'Never',
  tokenExpires: 'Expires',
  tokenExpired: 'Expired. Rotate the token.',
  tokenExpiresSoon: 'Expires soon. Rotate the token before then.',
  tokenDays: 'Valid for (days)',
  tokenDaysHint:
    'Applies when you generate or rotate the token: 1 to 730 days. Once it expires, the identity provider is refused until you rotate it.',
  generate: 'Generate token',
  rotate: 'Rotate token',
  revoke: 'Revoke token',
  tokenShownTitle: 'SCIM token',
  tokenShownBody:
    'Copy this token into the identity provider now. It is shown only once and cannot be retrieved later.',
  rotateTitle: 'Rotate the token?',
  rotateBody:
    'The current token stops working immediately. Provisioning fails until you enter the new token at the identity provider.',
  revokeTitle: 'Revoke the token?',
  revokeBody:
    'Provisioning stops until you generate a new token. People and groups that were provisioned stay as they are.',
  revoked: 'Token revoked.',
}
