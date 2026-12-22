// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { newQuery } from '@/test/query-menu'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const docId = '0190f2f0-0000-7000-8000-0000000000d1'
const qId = '0190f2f0-0000-7000-8000-0000000000a1'
const sqlId = '0190f2f0-0000-7000-8000-0000000000a2'

const item = {
  collectionId: null,
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}
const question = {
  ...item,
  id: qId,
  kind: 'question',
  name: 'Revenue by country',
  definition: {
    kind: 'semantic',
    query: { measures: ['orders.revenue'], dimensions: [{ field: 'orders.country' }] },
    visualisation: { type: 'bar' },
  },
}
const badQuestion = {
  ...item,
  id: sqlId,
  kind: 'question',
  name: 'Broken',
  definition: { kind: 'sql', sql: 'select 1' },
}
const doc = {
  ...item,
  id: docId,
  kind: 'document',
  name: 'Q4 sales review',
  version: 2,
  definition: {
    schemaVersion: 1,
    queries: [],
    reports: [{ id: 'r1', name: 'O', layout: 'canvas', blocks: [] }],
  },
}
const result = {
  queryId: 'q1',
  columns: [
    { name: 'orders.country', type: 'string', semantic: { role: 'dimension' } },
    { name: 'orders.revenue', type: 'decimal', semantic: { role: 'measure' } },
  ],
  data: [
    ['SE', 'NO'],
    ['10', '20'],
  ],
  rowCount: 2,
  truncated: false,
}

const handlers = () => ({
  [`GET /api/v1/documents/${docId}`]: () => jsonResponse(doc),
  'GET /api/v1/permissions/mine': () =>
    jsonResponse({
      permissions: ['content.read', 'content.create', 'query.builder', 'query.sql'].map((key) => ({
        key,
        description: key,
      })),
    }),
  'GET /api/v1/semantic/models': () => jsonResponse([]),
  'POST /api/v1/semantic/query': () => jsonResponse(result),
  'GET /api/v1/collections': () => jsonResponse({ items: [] }),
  'GET /api/v1/content': () => jsonResponse({ items: [question, badQuestion] }),
  [`GET /api/v1/questions/${qId}`]: () => jsonResponse(question),
  [`GET /api/v1/questions/${sqlId}`]: () => jsonResponse(badQuestion),
})

function must<T>(v: T | null | undefined): T {
  if (v === null || v === undefined) throw new Error('expected a value')
  return v
}

const calls = (fetchMock: ReturnType<typeof mockApi>, method: string, path: string) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)

beforeEach(async () => {
  localStorage.clear()
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('saved questions in documents', () => {
  it('adds a saved question to the query panel as a copy and leaves the question alone', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi(handlers())
    await renderApp(`/documents/${docId}`)
    await user.click(must((await screen.findAllByRole('button', { name: 'Edit queries…' }))[0]))
    const panel = await screen.findByRole('dialog', { name: 'Queries' })
    await newQuery(user, panel, 'Add saved question…')

    const picker = await screen.findByRole('dialog', { name: 'Add a saved question' })
    expect(await axeViolations(picker)).toEqual([])
    // A question without a usable query is refused with a message, nothing is added.
    await user.click(await within(picker).findByRole('button', { name: 'Add Broken' }))
    expect(
      await screen.findByText('This question has no query that a document can use.'),
    ).toBeVisible()
    expect(
      within(panel).queryByRole('button', { name: /Revenue by country/ }),
    ).not.toBeInTheDocument()

    await user.type(within(picker).getByRole('searchbox', { name: 'Find a question' }), 'country')
    expect(within(picker).queryByRole('button', { name: 'Add Broken' })).not.toBeInTheDocument()
    await user.click(within(picker).getByRole('button', { name: 'Add Revenue by country' }))

    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Add a saved question' })).not.toBeInTheDocument()
    })
    expect(await within(panel).findByRole('textbox', { name: 'Query name' })).toHaveValue(
      'Revenue by country',
    )
    // Nothing was written to the question.
    const writes = fetchMock.mock.calls
      .map(([input]) => input as Request)
      .filter((r) => r.method !== 'GET' && new URL(r.url).pathname.startsWith('/api/v1/questions'))
    expect(writes).toEqual([])
  })

  it('opens /documents/new?fromQuestion as a new document holding the question', async () => {
    const fetchMock = mockApi({
      ...handlers(),
      'POST /api/v1/documents': () => jsonResponse(doc, 201),
    })
    await renderApp(`/documents/new?fromQuestion=${qId}`)
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', '/api/v1/documents')).toHaveLength(1)
    })
    const body = (await calls(fetchMock, 'POST', '/api/v1/documents')[0]?.clone().json()) as {
      name: string
      definition: { queries: { name: string; query: unknown }[]; reports: { blocks: unknown[] }[] }
    }
    expect(body.name).toBe('Revenue by country (document)')
    expect(body.definition.queries[0]?.query).toMatchObject({
      kind: 'semantic',
      measures: ['orders.revenue'],
    })
    expect(body.definition.reports[0]?.blocks[0]).toMatchObject({ type: 'chart', kind: 'column' })
    // Then the editor of the new document opens.
    expect(await screen.findByRole('region', { name: 'Document editor' })).toBeVisible()
    expect(calls(fetchMock, 'PUT', `/api/v1/questions/${qId}`)).toHaveLength(0)
  })

  it('says so when the question cannot be opened, and offers the way back', async () => {
    mockApi({ ...handlers(), 'POST /api/v1/documents': () => jsonResponse(doc, 201) })
    await renderApp(`/documents/new?fromQuestion=${sqlId}`)
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The question could not be opened as a document.',
    )
    expect(screen.getByRole('link', { name: 'Back to documents' })).toHaveAttribute(
      'href',
      '/documents',
    )
  })

  it('links "Open as document" from the question page', async () => {
    mockApi({
      ...handlers(),
      [`GET /api/v1/questions/${qId}/versions`]: () => jsonResponse({ items: [] }),
    })
    await renderApp(`/questions/${qId}`)
    const link = await screen.findByRole('link', { name: 'Open as document' })
    expect(link).toHaveAttribute('href', `/documents/new?fromQuestion=${qId}`)
  })
})
