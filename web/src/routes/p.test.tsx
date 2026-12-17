// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations as axe } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const secret = 'test-link'
const dashboardId = '0190f2f0-0000-7000-8000-0000000000d2'
const problem = (status: number) =>
  jsonResponse({ status, title: 'No' }, status, 'application/problem+json')

const open = {
  requiresPassword: false,
  dashboardId,
  name: 'Public board',
  expiresAt: '2030-01-01T00:00:00Z',
  cards: [],
  definition: {
    schemaVersion: 1,
    tabs: [{ id: 't1', name: 'Main' }],
    cards: [
      {
        id: 'c1',
        tab: 't1',
        type: 'text',
        title: 'Notes',
        markdown: 'Hello **all**',
        x: 0,
        y: 0,
        w: 6,
        h: 3,
      },
    ],
  },
}

let needsPassword = false
let seen: { path: string; unlock: string | null }[] = []

beforeEach(async () => {
  needsPassword = false
  seen = []
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const req = input instanceof Request ? input : new Request(String(input), init)
    const url = new URL(req.url)
    seen.push({ path: url.pathname, unlock: req.headers.get('X-Public-Link-Unlock') })
    if (url.pathname === `/api/v1/public/links/${secret}`) {
      if (needsPassword && req.headers.get('X-Public-Link-Unlock') !== 'tok') {
        return jsonResponse({ requiresPassword: true })
      }
      return jsonResponse(open)
    }
    if (url.pathname === `/api/v1/public/links/${secret}/unlock`) {
      const body = (await req.json()) as { password: string }
      return body.password === 'right'
        ? jsonResponse({ token: 'tok', expiresAt: '2030-01-01T00:00:00Z' })
        : problem(401)
    }
    return problem(404)
  })
})

describe('public dashboard link', () => {
  it('shows the dashboard without a session and without the app shell', async () => {
    await renderApp(`/p/${secret}`, { session: null })
    expect(await screen.findByRole('heading', { name: 'Public board' })).toBeInTheDocument()
    expect(await screen.findByText('Hello')).toBeInTheDocument()
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument()
    expect(seen.every((c) => !c.path.startsWith('/api/v1/session'))).toBe(true)
    expect(await axe()).toEqual([])
  })

  it('asks for the password and opens with the unlock token', async () => {
    needsPassword = true
    await renderApp(`/p/${secret}`, { session: null })
    const field = await screen.findByLabelText('Password')
    await userEvent.type(field, 'wrong')
    await userEvent.click(screen.getByRole('button', { name: 'Open dashboard' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('The password is not correct.')
    expect(await axe()).toEqual([])

    await userEvent.clear(field)
    await userEvent.type(field, 'right')
    await userEvent.click(screen.getByRole('button', { name: 'Open dashboard' }))
    expect(await screen.findByRole('heading', { name: 'Public board' })).toBeInTheDocument()
    await waitFor(() => {
      expect(seen.some((c) => c.unlock === 'tok')).toBe(true)
    })
  })

  it('says only that the link does not work when it is unknown, expired or revoked', async () => {
    await renderApp('/p/kpl_missing', { session: null })
    expect(await screen.findByText('This link does not work')).toBeInTheDocument()
  })
})
