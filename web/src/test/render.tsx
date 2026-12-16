// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { render } from '@testing-library/react'
import { vi } from 'vitest'

import { type Session, sessionKey, setCsrfToken } from '@/api/auth'
import { AppProviders } from '@/app-providers'
import { createAppRouter, createQueryClient } from '@/router'

export const testUser: Session['user'] = {
  id: '01936b2e-0000-7000-8000-000000000001',
  kind: 'user',
  email: 'ada@example.com',
  displayName: 'Ada Lovelace',
  status: 'active',
  hasPassword: true,
  createdAt: '2026-01-01T00:00:00Z',
}

export const testSession: Session = {
  user: testUser,
  csrfToken: 'test-csrf-token',
  authMethod: 'password',
  authenticatedAt: '2026-01-01T00:00:00Z',
}

interface RenderOptions {
  /** The signed-in session; null renders the app signed out. */
  session?: Session | null
}

/**
 * Renders the whole app (shell included) at `path`. By default a user is
 * signed in, so pages behind the session guard render without mocking the
 * session endpoint; pass `session: null` to start signed out.
 */
export async function renderApp(path = '/', { session = testSession }: RenderOptions = {}) {
  const queryClient = createQueryClient()
  queryClient.setDefaultOptions({ queries: { retry: false } })
  if (session) {
    queryClient.setQueryData(sessionKey, session)
    setCsrfToken(session.csrfToken)
  } else {
    setCsrfToken(undefined)
  }
  const router = createAppRouter(queryClient, createMemoryHistory({ initialEntries: [path] }))
  const result = render(
    <AppProviders queryClient={queryClient}>
      <RouterProvider router={router} />
    </AppProviders>,
  )
  await router.load()
  return { ...result, router, queryClient }
}

export function jsonResponse(body: unknown, status = 200, contentType = 'application/json') {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': contentType } })
}

export function problemResponse(
  status: number,
  title: string,
  extra: Record<string, unknown> = {},
) {
  return jsonResponse(
    { type: 'about:blank', title, status, ...extra },
    status,
    'application/problem+json',
  )
}

type Handler = (request: Request) => Response | Promise<Response>

/**
 * Mocks fetch with handlers keyed by "METHOD /path". Unknown requests get a
 * 404 problem. Returns the spy so tests can inspect the requests.
 */
export function mockApi(handlers: Record<string, Handler>) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const key = `${request.method} ${new URL(request.url).pathname}`
    const handler = handlers[key]
    return handler ? handler(request) : problemResponse(404, `No mock for ${key}`)
  })
}
