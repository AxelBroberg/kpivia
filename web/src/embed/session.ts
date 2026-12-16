// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { api, ApiError, unwrap } from '@/api/client'

/**
 * The embed session token lives here and nowhere else: not in storage, not in
 * the URL, not in the query cache. It is sent as a bearer token, so embedded
 * pages need no cookies (ADR-0022).
 */
let token: string | undefined

export function setEmbedToken(next: string | undefined) {
  token = next
}

export function hasEmbedToken(): boolean {
  return token !== undefined
}

api.use({
  onRequest({ request }) {
    if (token && !request.headers.has('Authorization')) {
      request.headers.set('Authorization', `Bearer ${token}`)
    }
    return request
  },
})

export interface EmbedSession {
  token: string
  expiresAt: Date
  displayName: string
}

export async function fetchEmbedConfig(signal?: AbortSignal) {
  return unwrap(await api.GET('/api/v1/embed/config', { signal, credentials: 'omit' }))
}

/** Exchanges a Microsoft Entra ID access token for a Kpivia embed session. */
export async function exchangeMicrosoftToken(accessToken: string): Promise<EmbedSession> {
  const result = await api.POST('/api/v1/embed/microsoft/session', {
    body: { accessToken },
    // The token is the credential; never send or accept cookies here.
    credentials: 'omit',
  })
  if (result.response.status === 401 || result.response.status === 403) {
    throw new ApiError(result.response.status)
  }
  const data = unwrap(result)
  return { token: data.token, expiresAt: new Date(data.expiresAt), displayName: data.displayName }
}

/** How long before expiry a new session is requested. */
export const RENEW_BEFORE_MS = 60_000

/** Milliseconds until the session should be renewed (at least 10 seconds). */
export function renewDelay(expiresAt: Date, now = Date.now()): number {
  return Math.max(10_000, expiresAt.getTime() - now - RENEW_BEFORE_MS)
}
