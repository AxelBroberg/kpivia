// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const newId = '0190f2f0-0000-7000-8000-0000000000e1'
const model = '0190f2f0-0000-7000-8000-0000000000b1'
const base = {
  kind: 'question',
  collectionId: null,
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}
const dashboard = {
  ...base,
  id,
  kind: 'dashboard',
  name: 'Sales overview',
  definition: {
    schemaVersion: 1,
    tabs: [{ id: 't1', name: 'Overview' }],
    cards: [
      { id: 'c1', tab: 't1', type: 'question', questionId: 'qa', x: 0, y: 0, w: 6, h: 6 },
      {
        id: 'c2',
        tab: 't1',
        type: 'question',
        questionId: 'qb',
        title: 'Raw',
        x: 6,
        y: 0,
        w: 6,
        h: 6,
      },
    ],
    filters: [
      {
        id: 'f1',
        label: 'Region',
        type: 'text',
        op: 'eq',
        mappings: [{ modelId: model, field: 'orders.region' }],
      },
    ],
  },
}
const questions: Record<string, unknown> = {
  qa: {
    ...base,
    id: 'qa',
    name: 'Revenue',
    definition: {
      kind: 'semantic',
      modelId: model,
      query: { measures: ['orders.revenue'], dimensions: [{ field: 'orders.region' }] },
      visualisation: { type: 'bar' },
    },
  },
  qb: {
    ...base,
    id: 'qb',
    name: 'Raw rows',
    definition: { kind: 'sql', dataSourceId: 'ds1', sql: 'select 1 as n' },
  },
}

let permissions: string[] = []
let created: { name: string; definition: { queries: { query: { kind: string } }[] } } | undefined

async function route(req: Request) {
  const url = new URL(req.url)
  if (url.pathname === `/api/v1/dashboards/${id}`) return jsonResponse(dashboard)
  if (url.pathname === '/api/v1/permissions/mine') {
    return jsonResponse({ permissions: permissions.map((key) => ({ key, description: key })) })
  }
  const question = /^\/api\/v1\/questions\/(\w+)$/.exec(url.pathname)
  if (question?.[1]) return jsonResponse(questions[question[1]])
  if (url.pathname === '/api/v1/documents' && req.method === 'POST') {
    created = (await req.json()) as typeof created
    return jsonResponse(
      {
        ...base,
        id: newId,
        kind: 'document',
        name: created?.name,
        definition: created?.definition,
      },
      201,
    )
  }
  if (url.pathname === `/api/v1/documents/${newId}`) {
    return jsonResponse({
      ...base,
      id: newId,
      kind: 'document',
      name: created?.name,
      definition: created?.definition,
    })
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  created = undefined
  globalThis.history.replaceState(null, '', '/')
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('Convert to document', () => {
  it('creates a new document with the queries and prompts and opens it in Reading mode', async () => {
    permissions = ['content.read', 'content.create', 'query.sql']
    const user = userEvent.setup()
    const { container } = await renderApp(`/dashboards/${id}`)
    const button = await screen.findByRole('button', { name: 'Convert to document' })
    await waitFor(() => {
      expect(screen.queryAllByLabelText('Loading…')).toHaveLength(0)
    })
    expect(await axeViolations(container)).toEqual([])
    await user.click(button)
    // Reading mode: no ribbon, a way back to Design.
    await screen.findByRole('button', { name: 'Design' })
    expect(created?.name).toBe('Sales overview (document)')
    expect(created?.definition.queries.map((q) => q.query.kind)).toEqual(['semantic', 'sql'])
    expect(screen.queryByRole('toolbar', { name: 'Ribbon' })).toBeNull()
    // The dashboard was only read.
    const writes = vi
      .mocked(globalThis.fetch)
      .mock.calls.map(([r]) => r as Request)
      .filter((r) => r.method !== 'GET' && !new URL(r.url).pathname.endsWith('/run'))
    expect(writes.map((r) => `${r.method} ${new URL(r.url).pathname}`)).toEqual([
      'POST /api/v1/documents',
    ])
  })

  it('leaves out SQL cards without query.sql and says so', async () => {
    permissions = ['content.read', 'content.create']
    const user = userEvent.setup()
    await renderApp(`/dashboards/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Convert to document' }))
    await waitFor(() => {
      expect(created).toBeDefined()
    })
    expect(created?.definition.queries.map((q) => q.query.kind)).toEqual(['semantic'])
    expect(JSON.stringify(created)).not.toContain('select 1')
    expect(JSON.stringify(created)).toContain('Not converted from the dashboard')
    expect(await screen.findByText('1 card was not converted')).toBeInTheDocument()
  })

  it('is not offered to people who cannot create documents', async () => {
    permissions = ['content.read']
    await renderApp(`/dashboards/${id}`)
    await screen.findByRole('button', { name: 'Share' })
    await waitFor(() => {
      expect(
        vi
          .mocked(globalThis.fetch)
          .mock.calls.some(([r]) =>
            new URL((r as Request).url).pathname.endsWith('/permissions/mine'),
          ),
      ).toBe(true)
    })
    expect(screen.queryByRole('button', { name: 'Convert to document' })).toBeNull()
  })
})
