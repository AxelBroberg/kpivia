// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations as axe } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const host = 'https://contoso.sharepoint.com'

const dashboard = {
  id,
  kind: 'dashboard',
  collectionId: null,
  name: 'Sales overview',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
  definition: {
    schemaVersion: 1,
    tabs: [{ id: 't1', name: 'Overview' }],
    cards: [
      {
        id: 'c1',
        tab: 't1',
        type: 'text',
        title: 'Notes',
        markdown: 'Hello **team**',
        x: 0,
        y: 0,
        w: 6,
        h: 3,
      },
    ],
    filters: [
      { id: 'region', label: 'Region', type: 'text', op: 'eq', mappings: [], default: 'EU' },
    ],
  },
}

interface Call {
  path: string
  authorization: string | null
  credentials: string
  body?: unknown
}
let calls: Call[] = []
let config = { microsoft: true, hostOrigins: [host] }
let exchangeStatus = 200

async function route(req: Request) {
  if (process.env.DEBUG_EMBED) console.log(req.method, req.url)
  const url = new URL(req.url)
  calls.push({
    path: url.pathname,
    authorization: req.headers.get('Authorization'),
    credentials: req.credentials,
    body: req.method === 'POST' ? await req.clone().json() : undefined,
  })
  if (url.pathname === '/api/v1/embed/config') return jsonResponse(config)
  if (url.pathname === '/api/v1/embed/microsoft/session') {
    if (exchangeStatus !== 200)
      return jsonResponse(
        { status: exchangeStatus, title: 'No' },
        exchangeStatus,
        'application/problem+json',
      )
    return jsonResponse({
      token: 'kpv_embedsession',
      expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
      displayName: 'Grace',
      scopes: ['content.read'],
    })
  }
  if (url.pathname === `/api/v1/dashboards/${id}`) return jsonResponse(dashboard)
  return jsonResponse({}, 404)
}

let frame: HTMLIFrameElement
let parentPost: ReturnType<typeof vi.fn<(message: unknown, target: unknown) => void>>
const realParent = Object.getOwnPropertyDescriptor(window, 'parent')

/** axe talks to window.parent, so run it with the real one. */
async function axeViolations() {
  Object.defineProperty(window, 'parent', { configurable: true, value: window })
  frame.remove()
  try {
    return await axe()
  } finally {
    document.body.append(frame)
  }
}

function sentToHost(type: string) {
  return parentPost.mock.calls
    .map((c) => c[0] as { type: string; nonce: string })
    .filter((m) => m.type === type)
}

function hostSays(data: unknown, origin = host) {
  window.dispatchEvent(new MessageEvent('message', { data, origin, source: frame.contentWindow }))
}

beforeEach(async () => {
  calls = []
  config = { microsoft: true, hostOrigins: [host] }
  exchangeStatus = 200
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) =>
    route(input instanceof Request ? input : new Request(String(input), init)),
  )
  frame = document.createElement('iframe')
  document.body.append(frame)
  parentPost = vi.fn<(message: unknown, target: unknown) => void>()
  const win = frame.contentWindow
  if (!win) throw new Error('no frame window')
  vi.spyOn(win, 'postMessage').mockImplementation(((message: unknown, target?: unknown) => {
    parentPost(message, target)
  }) as typeof win.postMessage)
  Object.defineProperty(window, 'parent', { configurable: true, value: frame.contentWindow })
})

afterEach(() => {
  frame.remove()
  if (realParent) Object.defineProperty(window, 'parent', realParent)
})

describe('embedded dashboard', () => {
  it(
    'signs in with the host token and shows the dashboard read-only',
    { timeout: 20_000 },
    async () => {
      await renderApp(`/embed/dashboards/${id}?hostOrigin=${encodeURIComponent(host)}`, {
        session: null,
      })
      await waitFor(() => {
        expect(sentToHost('ready')).toHaveLength(1)
      })
      // Only the allow-listed host origin is ever written to.
      expect(parentPost.mock.calls.every((c) => c[1] === host)).toBe(true)
      await waitFor(() => {
        expect(sentToHost('token-request')).toHaveLength(1)
      })

      // Messages from other origins, other windows, or with another nonce do nothing.
      const nonce = sentToHost('token-request')[0]?.nonce ?? ''
      hostSays(
        { source: 'kpivia-host', type: 'token', nonce, accessToken: 'evil' },
        'https://evil.example.com',
      )
      window.dispatchEvent(
        new MessageEvent('message', {
          data: { source: 'kpivia-host', type: 'token', nonce, accessToken: 'evil' },
          origin: host,
          source: window,
        }),
      )
      expect(calls.some((c) => c.path === '/api/v1/embed/microsoft/session')).toBe(false)
      expect(screen.getByRole('status')).toBeInTheDocument()
    },
  )

  it(
    'exchanges the token and sends only the bearer token afterwards',
    { timeout: 20_000 },
    async () => {
      await renderApp(`/embed/dashboards/${id}?hostOrigin=${encodeURIComponent(host)}`, {
        session: null,
      })
      await waitFor(() => {
        expect(sentToHost('ready')).toHaveLength(1)
      })
      // The first token request is made once the page is connected.
      await waitFor(() => {
        expect(sentToHost('token-request').length).toBeGreaterThan(0)
      })
      const nonce = sentToHost('token-request')[0]?.nonce ?? ''
      hostSays({ source: 'kpivia-host', type: 'theme', theme: 'dark' })
      hostSays({ source: 'kpivia-host', type: 'token', nonce, accessToken: 'entra-token' })

      await screen.findByRole('heading', { level: 1, name: 'Sales overview' })
      const exchange = calls.find((c) => c.path === '/api/v1/embed/microsoft/session')
      expect(exchange?.body).toEqual({ accessToken: 'entra-token' })
      expect(exchange?.credentials).toBe('omit')
      expect(exchange?.authorization).toBeNull()
      const dash = calls.find((c) => c.path === `/api/v1/dashboards/${id}`)
      expect(dash?.authorization).toBe('Bearer kpv_embedsession')
      // Read-only: no edit, share or delete controls, whatever the roles.
      expect(screen.queryByRole('button', { name: /edit|share|delete/i })).toBeNull()
      expect(screen.getByLabelText(/Region/)).toHaveValue('EU')
      expect(document.documentElement).toHaveClass('dark')
      expect(await axeViolations()).toEqual([])
    },
  )
})

describe('embedded page problems', () => {
  it('refuses a host origin that is not on the allow-list', async () => {
    await renderApp(
      `/embed/dashboards/${id}?hostOrigin=${encodeURIComponent('https://evil.example.com')}`,
      { session: null },
    )
    expect(await screen.findByRole('alert')).toHaveTextContent(/may not be shown on this site/)
    expect(parentPost).not.toHaveBeenCalled()
    expect(calls.some((c) => c.path === '/api/v1/embed/microsoft/session')).toBe(false)
  })

  it('says so when embedding is not set up', async () => {
    config = { microsoft: false, hostOrigins: [] }
    await renderApp(`/embed/dashboards/${id}?hostOrigin=${encodeURIComponent(host)}`, {
      session: null,
    })
    expect(await screen.findByRole('alert')).toHaveTextContent(/not set up on this Kpivia server/)
    expect(await axeViolations()).toEqual([])
  })

  it('says so when the page is opened outside a host', async () => {
    if (realParent) Object.defineProperty(window, 'parent', realParent)
    await renderApp(`/embed/dashboards/${id}?hostOrigin=${encodeURIComponent(host)}`, {
      session: null,
    })
    expect(await screen.findByRole('alert')).toHaveTextContent(
      /Open this page from Microsoft Teams/,
    )
  })

  it(
    'shows a clear message when Kpivia rejects the Microsoft token',
    { timeout: 20_000 },
    async () => {
      exchangeStatus = 401
      await renderApp(`/embed/dashboards/${id}?hostOrigin=${encodeURIComponent(host)}`, {
        session: null,
      })
      await waitFor(() => {
        expect(sentToHost('token-request').length).toBeGreaterThan(0)
      })
      hostSays({
        source: 'kpivia-host',
        type: 'token',
        nonce: sentToHost('token-request')[0]?.nonce,
        accessToken: 'bad',
      })
      expect(await screen.findByRole('alert')).toHaveTextContent(
        /did not accept your Microsoft sign-in/,
      )
      expect(sentToHost('error')).toHaveLength(1)
      expect(calls.some((c) => c.path === `/api/v1/dashboards/${id}`)).toBe(false)
    },
  )
})
