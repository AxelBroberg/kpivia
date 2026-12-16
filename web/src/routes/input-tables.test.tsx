// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, problemResponse, renderApp } from '@/test/render'

const t1 = '0190f2f0-0000-7000-8000-0000000000c1'
const t2 = '0190f2f0-0000-7000-8000-0000000000c2'
const ds = '0190f2f0-0000-7000-8000-0000000000d1'

const table = (id: string, name: string, level: string) => ({
  id,
  slug: name.toLowerCase(),
  name,
  description: '',
  columns: [],
  readScope: 'all',
  writeScope: 'own',
  retentionDays: null,
  version: 1,
  level,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
})

let published = false
const puts: unknown[] = []
let putStatus = 200

async function route(req: Request) {
  const url = new URL(req.url)
  if (url.pathname === '/api/v1/input-tables') {
    return jsonResponse({ items: [table(t1, 'Budget', 'manage'), table(t2, 'Notes', 'edit')] })
  }
  if (url.pathname === '/api/v1/datasources') {
    return jsonResponse({
      items: [
        { id: ds, name: 'Inputs', kind: 'uploads' },
        { id: 'x', name: 'Warehouse', kind: 'postgres' },
      ],
    })
  }
  if (url.pathname === `/api/v1/input-tables/${t1}/publication`) {
    if (req.method === 'PUT') {
      puts.push(await req.json())
      if (putStatus === 422) return problemResponse(422, 'could not write to the data source')
      published = true
      return jsonResponse({
        sourceId: ds,
        table: 'budget',
        publishedAt: null,
        pending: true,
        error: '',
      })
    }
    if (req.method === 'DELETE') {
      published = false
      return new Response(null, { status: 204 })
    }
    return published
      ? jsonResponse({ sourceId: ds, table: 'budget', publishedAt: null, pending: true, error: '' })
      : problemResponse(404, 'not found')
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  published = false
  puts.length = 0
  putStatus = 200
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('input tables page', () => {
  it(
    'offers publishing only to managers and publishes to an uploads source',
    { timeout: 20_000 },
    async () => {
      const user = userEvent.setup()
      const { container } = await renderApp('/input-tables')
      await screen.findByText('Budget')
      expect(screen.getAllByRole('button', { name: /^Publishing of/ })).toHaveLength(1)

      await user.click(screen.getByRole('button', { name: 'Publishing of Budget' }))
      const dialog = await screen.findByRole('dialog')
      // Only uploads data sources are offered.
      expect(screen.queryByRole('option', { name: 'Warehouse' })).not.toBeInTheDocument()
      await user.selectOptions(await screen.findByLabelText('Data source'), 'Inputs')
      await user.click(screen.getByRole('button', { name: 'Publish' }))
      await waitFor(() => {
        expect(puts).toEqual([{ sourceId: ds, table: 'budget' }])
      })
      expect(await screen.findByText('Published as budget in Inputs.')).toBeInTheDocument()
      expect(screen.getByText('Changes have not reached the copy yet.')).toBeInTheDocument()
      expect(await axeViolations(dialog)).toEqual([])
      expect(await axeViolations(container)).toEqual([])

      await user.click(screen.getByRole('button', { name: 'Stop publishing' }))
      expect(await screen.findByLabelText('Data source')).toBeInTheDocument()
    },
  )

  it('shows why publishing failed', { timeout: 20_000 }, async () => {
    const user = userEvent.setup()
    putStatus = 422
    await renderApp('/input-tables')
    await user.click(await screen.findByRole('button', { name: 'Publishing of Budget' }))
    await user.selectOptions(await screen.findByLabelText('Data source'), 'Inputs')
    await user.click(screen.getByRole('button', { name: 'Publish' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('could not write')
  })
})
