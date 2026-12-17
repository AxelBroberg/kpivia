// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions, type QueryClient } from '@tanstack/react-query'

import { changeLanguage, isLanguage, LANGUAGE_STORAGE_KEY, setLanguageSaver } from '@/i18n'
import { setFormatRegion } from '@/lib/format-region'
import { clearOfflineData } from '@/lib/offline/idb'

import { api, ApiError, unwrap } from './client'
import type { components } from './schema.gen'

export type Session = components['schemas']['Session']
export type User = components['schemas']['User']
export type SessionInfo = components['schemas']['SessionInfo']
export type Invitation = components['schemas']['Invitation']

/**
 * CSRF token of the current session. Every unsafe request carries it in
 * X-CSRF-Token (see the middleware below); it changes whenever a new session
 * starts, so it is updated from every session response.
 */
let csrfToken: string | undefined

export function setCsrfToken(token: string | undefined) {
  csrfToken = token
}

const UNSAFE = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

/** Dispatched on globalThis when an API call reports that the session ended. */
export const UNAUTHENTICATED_EVENT = 'kpivia:unauthenticated'

/** Endpoints whose 401 means "wrong credentials", not "session ended". */
const AUTH_PATHS = [
  '/api/v1/auth/session',
  '/api/v1/auth/login',
  '/api/v1/auth/password',
  '/api/v1/auth/mfa/verify',
  '/api/v1/auth/mfa/passkey/options',
  '/api/v1/auth/passkey/login',
  '/api/v1/auth/passkey/login/options',
  // A 401 here means Kpivia refused the Microsoft token, not that a session ended.
  '/api/v1/embed/microsoft/session',
]

api.use({
  onRequest({ request }) {
    if (csrfToken && UNSAFE.has(request.method)) {
      request.headers.set('X-CSRF-Token', csrfToken)
    }
    return request
  },
  onResponse({ request, response }) {
    const path = new URL(request.url).pathname
    // A 401 from a public link means its password is missing or wrong, not that a session ended.
    const own = AUTH_PATHS.includes(path) || path.startsWith('/api/v1/public/')
    if (response.status === 401 && !own) {
      globalThis.dispatchEvent(new Event(UNAUTHENTICATED_EVENT))
    }
    return response
  },
})

export const sessionKey = ['auth', 'session'] as const

/** The signed-in session, or null when signed out. */
export const sessionQueryOptions = queryOptions({
  queryKey: sessionKey,
  queryFn: async ({ signal }): Promise<Session | null> => {
    const result = await api.GET('/api/v1/auth/session', { signal })
    if (result.response.status === 401) {
      setCsrfToken(undefined)
      return null
    }
    const session = unwrap(result)
    setCsrfToken(session.csrfToken)
    // The saved region follows the person across devices.
    if (session.user.formatRegion !== undefined) setFormatRegion(session.user.formatRegion)
    // So does the language: a choice saved on the server wins over this
    // browser's; a choice made here before the first sign-in is saved instead.
    const saved = session.user.language
    if (isLanguage(saved)) {
      if (localStorage.getItem(LANGUAGE_STORAGE_KEY) !== saved)
        void changeLanguage(saved, false).then(() => {
          try {
            localStorage.setItem(LANGUAGE_STORAGE_KEY, saved)
          } catch {
            /* not persisted */
          }
        })
    } else {
      const local = localStorage.getItem(LANGUAGE_STORAGE_KEY)
      if (isLanguage(local)) void saveLanguage(local).catch(() => undefined)
    }
    return session
  },
  staleTime: 60 * 1000,
})

export const setupStatusQueryOptions = queryOptions({
  queryKey: ['auth', 'setup'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/auth/setup', { signal })),
  staleTime: 0,
})

export const usersQueryOptions = queryOptions({
  queryKey: ['users'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/users', { signal })),
})

export const sessionsQueryOptions = queryOptions({
  queryKey: ['auth', 'sessions'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/auth/sessions', { signal })),
})

/** Stores a newly created session (sign-in, setup, accepted invite). */
export function signedIn(queryClient: QueryClient, session: Session) {
  setCsrfToken(session.csrfToken)
  queryClient.setQueryData(sessionKey, session)
}

/** Forgets everything cached for the previous user. */
export function signedOut(queryClient: QueryClient) {
  setCsrfToken(undefined)
  // Offline snapshots and their key go with the session (ADR-0030).
  void clearOfflineData()
  queryClient.clear()
  queryClient.setQueryData(sessionKey, null)
}

/** Stable error code of an API error (see the Problem schema), if any. */
export function errorCode(error: unknown): string | undefined {
  return error instanceof ApiError ? error.problem?.code : undefined
}

/** Extension member of an API error, such as minLength. */
export function problemValue(error: unknown, key: string): unknown {
  return error instanceof ApiError
    ? (error.problem as Record<string, unknown> | undefined)?.[key]
    : undefined
}

/** Reads the single-use token from the URL fragment (#token=...). */
export function tokenFromHash(hash: string): string {
  return new URLSearchParams(hash.replace(/^#/, '')).get('token') ?? ''
}

/** Saves the signed-in person's format region on the server. */
export async function saveFormatRegion(formatRegion: string): Promise<User> {
  return unwrap(await api.PUT('/api/v1/auth/preferences', { body: { formatRegion } }))
}

/** Saves the signed-in person's interface language on the server. */
export async function saveLanguage(language: string): Promise<User> {
  return unwrap(await api.PUT('/api/v1/auth/preferences', { body: { language } }))
}

// A language picked while signed in follows the person across devices.
setLanguageSaver((language) => {
  if (csrfToken) void saveLanguage(language).catch(() => undefined)
})
