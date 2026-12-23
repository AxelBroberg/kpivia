// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d5'
const bob = '0190f2f0-0000-7000-8000-0000000000b0'
const source = {
  id,
  name: 'warehouse',
  description: '',
  kind: 'postgres',
  version: 1,
  options: {},
  secretsSet: [],
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

let permissions: string[] = []
const puts: string[] = []

async function route(req: Request) {
  const path = new URL(req.url).pathname
  if (path === '/api/v1/permissions/mine')
    return jsonResponse({ permissions: permissions.map((key) => ({ key, description: key })) })
  if (path === `/api/v1/datasources/${id}`) return jsonResponse(source)
  if (path === `/api/v1/datasources/${id}/access`) {
    if (req.method === 'PUT') {
      puts.push(await req.clone().text())
      return new Response(null, { status: 204 })
    }
    return jsonResponse({ grants: [] })
  }
  if (path === '/api/v1/directory') {
    return jsonResponse({ items: [{ type: 'user', id: bob, displayName: 'Bob Builder' }] })
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  permissions = ['datasources.read', 'datasources.manage', 'content.share']
  puts.length = 0
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('sharing a data source', () => {
  it('grants a person view access', async () => {
    const user = userEvent.setup()
    await renderApp(`/data-sources/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Share' }))
    await user.type(await screen.findByLabelText('Find people or groups'), 'bo')
    await user.click(await screen.findByRole('button', { name: 'Add Bob Builder' }))
    await vi.waitFor(() => {
      expect(puts).toHaveLength(1)
    })
    expect(JSON.parse(puts[0] ?? '{}')).toEqual({
      principal: { type: 'user', id: bob },
      level: 'view',
    })
    expect(await axeViolations()).toEqual([])
  })

  it('offers no sharing without datasources.manage', async () => {
    permissions = ['datasources.read']
    await renderApp(`/data-sources/${id}`)
    await screen.findByRole('heading', { name: 'warehouse' })
    expect(screen.queryByRole('button', { name: 'Share' })).not.toBeInTheDocument()
  })
})
