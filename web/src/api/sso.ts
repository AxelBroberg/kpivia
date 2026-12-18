// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import { samlStartUrl } from './saml'
import type { components } from './schema.gen'

export type SsoProvider = components['schemas']['SsoProvider']
export type SsoProviderInput = components['schemas']['SsoProviderInput']
export type SsoSettings = components['schemas']['SsoSettings']
export type SsoTestResult = components['schemas']['SsoTestResult']
export type SsoGroupRole = components['schemas']['SsoGroupRole']

/** Providers for the sign-in page (public). */
export const ssoLoginProvidersQueryOptions = queryOptions({
  queryKey: ['auth', 'sso', 'providers'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/auth/sso/providers', { signal })),
  staleTime: 60_000,
})

export const ssoProvidersQueryOptions = queryOptions({
  queryKey: ['settings', 'sso', 'providers'],
  queryFn: async ({ signal }) =>
    unwrap(await api.GET('/api/v1/settings/sso/providers', { signal })).items,
})

export const ssoSettingsQueryOptions = queryOptions({
  queryKey: ['settings', 'sso'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/settings/sso', { signal })),
})

/** Start URL of a provider from the sign-in page, whatever its protocol. */
export function loginStartUrl(
  provider: { id: string; kind: 'oidc' | 'saml' },
  redirect?: string,
): string {
  return provider.kind === 'saml'
    ? samlStartUrl(provider.id, redirect)
    : ssoStartUrl(provider.id, redirect)
}

/** URL that starts a single sign-on; the browser navigates to it (a redirect chain follows). */
export function ssoStartUrl(providerId: string, redirect?: string): string {
  const base = `/api/v1/auth/sso/${encodeURIComponent(providerId)}/start`
  return redirect ? `${base}?redirect=${encodeURIComponent(redirect)}` : base
}

const GENERIC = 'error'
const CODES = [
  'sso_unavailable',
  'invalid_state',
  'idp_error',
  'exchange_failed',
  'token_invalid',
  'no_email',
  'email_unverified',
  'no_account',
  'privileged_account',
  'account_disabled',
  'seat_limit',
  'rate_limited',
] as const
export type SsoErrorCode = (typeof CODES)[number] | typeof GENERIC

/** Maps the ssoError query parameter to a known code; anything else is generic. */
export function ssoErrorCode(value: unknown): SsoErrorCode | undefined {
  if (typeof value !== 'string' || value === '') return undefined
  return (CODES as readonly string[]).includes(value) ? (value as SsoErrorCode) : GENERIC
}

export interface SsoMfaFragment {
  challenge: components['schemas']['MfaRequired']
  redirect: string
}

/**
 * Reads the second-factor step the callback put in the URL fragment
 * (`#mfa=<token>&methods=totp,recovery&redirect=/path`). Fragments are never
 * sent to servers.
 */
export function parseMfaFragment(hash: string): SsoMfaFragment | undefined {
  const params = new URLSearchParams(hash.startsWith('#') ? hash.slice(1) : hash)
  const token = params.get('mfa')
  if (!token) return undefined
  const known = new Set(['totp', 'recovery', 'passkey'])
  const methods = (params.get('methods') ?? '')
    .split(',')
    .filter((m): m is 'totp' | 'recovery' | 'passkey' => known.has(m))
  if (methods.length === 0) return undefined
  return {
    challenge: {
      mfaRequired: true,
      methods,
      challengeToken: token,
      // The server enforces the real expiry; this only fills the field.
      expiresAt: new Date(Date.now() + 5 * 60_000).toISOString(),
    },
    redirect: params.get('redirect') ?? '/',
  }
}
