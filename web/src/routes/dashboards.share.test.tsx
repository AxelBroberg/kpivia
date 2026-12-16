// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const bob = '0190f2f0-0000-7000-8000-0000000000b0'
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
  definition: { schemaVersion: 1, tabs: [{ id: 't1', name: 'Overview' }], cards: [] },
}

let grants: { principal: { type: string; id: string }; level: string }[] = []
const calls: { method: string; path: string; body: string }[] = []

async function route(req: Request) {
  const url = new URL(req.url)
  const body = req.method === 'PUT' ? await req.clone().text() : ''
  calls.push({ method: req.method, path: url.pathname + url.search, body })
  if (url.pathname === `/api/v1/dashboards/${id}`) return jsonResponse(dashboard)
  if (url.pathname === `/api/v1/dashboards/${id}/access`) {
    if (req.method === 'PUT') {
      const g = JSON.parse(body) as (typeof grants)[number]
      grants = g.level === 'none' ? [] : [g]
      return new Response(null, { status: 204 })
    }
    return jsonResponse({ grants })
  }
  if (url.pathname === '/api/v1/directory') {
    return jsonResponse({ items: [{ type: 'user', id: bob, displayName: 'Bob Builder' }] })
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  grants = []
  calls.length = 0
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('sharing a dashboard', () => {
  it('finds a person, grants view access and revokes it', async () => {
    const user = userEvent.setup()
    await renderApp(`/dashboards/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Share' }))
    const search = await screen.findByLabelText('Find people or groups')
    await user.type(search, 'bo')
    await user.click(await screen.findByRole('button', { name: 'Add Bob Builder' }))
    await screen.findByLabelText('Access level for Bob Builder')
    expect(JSON.parse(calls.find((c) => c.method === 'PUT')?.body ?? '{}')).toEqual({
      principal: { type: 'user', id: bob },
      level: 'view',
    })
    expect(await axeViolations()).toEqual([])
    await user.click(screen.getByRole('button', { name: 'Remove access for Bob Builder' }))
    await waitFor(() => {
      expect(screen.queryByLabelText('Access level for Bob Builder')).not.toBeInTheDocument()
    })
  })

  it('does not search for fewer than two characters', async () => {
    const user = userEvent.setup()
    await renderApp(`/dashboards/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Share' }))
    await user.type(await screen.findByLabelText('Find people or groups'), 'b')
    await new Promise((r) => setTimeout(r, 400))
    expect(calls.some((c) => c.path.startsWith('/api/v1/directory'))).toBe(false)
  })
})
