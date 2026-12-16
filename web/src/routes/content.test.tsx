// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { Collection, ContentItem, Question, SearchResult, VersionSummary } from '@/api/content'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp, testUser } from '@/test/render'

const sales: Collection = {
  id: '01940000-0000-7000-8000-0000000000a1',
  parentId: null,
  name: 'Sales reports',
  description: 'Everything about revenue',
  createdBy: testUser.id,
  createdAt: '2026-12-15T10:00:00Z',
  updatedAt: '2026-12-15T10:00:00Z',
}
const emea: Collection = {
  ...sales,
  id: '01940000-0000-7000-8000-0000000000a2',
  parentId: sales.id,
  name: 'EMEA',
}

const questionId = '01940000-0000-7000-8000-0000000000b1'
const item: ContentItem = {
  id: questionId,
  kind: 'question',
  collectionId: sales.id,
  name: 'Revenue by region',
  description: 'Quarterly',
  version: 2,
  createdBy: testUser.id,
  updatedBy: testUser.id,
  createdAt: '2026-12-15T10:00:00Z',
  updatedAt: '2026-12-15T11:00:00Z',
}
const question: Question = {
  ...item,
  definition: {
    kind: 'sql',
    dataSourceId: '01940000-0000-7000-8000-0000000000c1',
    sql: 'select region, sum(x) from t group by 1',
  },
}
const versions: VersionSummary[] = [
  {
    version: 2,
    name: 'Revenue by region',
    description: 'Quarterly',
    comment: 'Added grouping',
    restoredFrom: null,
    createdBy: testUser.id,
    createdAt: '2026-12-15T11:00:00Z',
  },
  {
    version: 1,
    name: 'Revenue',
    description: '',
    comment: '',
    restoredFrom: null,
    createdBy: testUser.id,
    createdAt: '2026-12-15T10:00:00Z',
  },
]

function requests(fetchMock: ReturnType<typeof mockApi>, method: string) {
  return fetchMock.mock.calls.map(([input]) => input as Request).filter((r) => r.method === method)
}

describe('collections page', () => {
  it('shows collections and questions, and has no axe violations', async () => {
    mockApi({
      'GET /api/v1/collections': () => jsonResponse({ items: [sales, emea] }),
      'GET /api/v1/content': () => jsonResponse({ items: [] }),
    })
    const { container } = await renderApp('/collections')
    expect(await screen.findByRole('link', { name: 'Sales reports' })).toBeVisible()
    // EMEA is nested, so it is not at the top level.
    expect(screen.queryByRole('link', { name: 'EMEA' })).not.toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('opens a collection with its subcollections and questions', async () => {
    mockApi({
      'GET /api/v1/collections': () => jsonResponse({ items: [sales, emea] }),
      'GET /api/v1/content': (r) =>
        jsonResponse({
          items: new URL(r.url).searchParams.get('collectionId') === sales.id ? [item] : [],
        }),
    })
    const { container } = await renderApp(`/collections?c=${sales.id}`)
    expect(await screen.findByRole('link', { name: 'EMEA' })).toBeVisible()
    expect(await screen.findByRole('link', { name: /Revenue by region/ })).toBeVisible()
    expect(screen.getByRole('navigation', { name: 'Collection path' })).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('creates a collection inside the open one', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/collections': () => jsonResponse({ items: [sales] }),
      'GET /api/v1/content': () => jsonResponse({ items: [] }),
      'POST /api/v1/collections': () => jsonResponse(emea, 201),
    })
    await renderApp(`/collections?c=${sales.id}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'New collection' }))
    const dialog = await screen.findByRole('dialog')
    expect(await axeViolations(dialog)).toEqual([])
    await user.type(within(dialog).getByLabelText('Name'), 'EMEA')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'POST')).toHaveLength(1)
    })
    const body = (await requests(fetchMock, 'POST')[0]?.clone().json()) as Record<string, unknown>
    expect(body).toMatchObject({ name: 'EMEA', parentId: sales.id })
  })

  it('explains missing permission', async () => {
    mockApi({
      'GET /api/v1/collections': () => problemResponse(403, 'Forbidden'),
      'GET /api/v1/content': () => problemResponse(403, 'Forbidden'),
    })
    await renderApp('/collections')
    expect(await screen.findByText(/content\.read/)).toBeVisible()
  })
})

describe('question page', () => {
  const handlers = {
    [`POST /api/v1/questions/${questionId}/run`]: () =>
      jsonResponse({ columns: [{ name: 'region', type: 'text' }], data: [['North']], rowCount: 1 }),
    [`GET /api/v1/questions/${questionId}`]: () => jsonResponse(question),
    [`GET /api/v1/questions/${questionId}/versions`]: () => jsonResponse({ items: versions }),
    [`GET /api/v1/questions/${questionId}/diff`]: () =>
      jsonResponse({ items: [{ path: 'name', before: 'Revenue', after: 'Revenue by region' }] }),
  }

  it('shows the definition and the version history', async () => {
    mockApi(handlers)
    const { container } = await renderApp(`/questions/${questionId}`)
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Revenue by region' }),
    ).toBeVisible()
    expect(screen.getByText(/select region/)).toBeVisible()
    expect(await screen.findByText('Added grouping')).toBeVisible()
    expect(screen.getByText('Current')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('runs the stored question through its own endpoint only', async () => {
    const fetchMock = mockApi(handlers)
    await renderApp(`/questions/${questionId}`)
    await screen.findByRole('heading', { level: 2, name: 'Result' })
    await waitFor(() => {
      expect(requests(fetchMock, 'POST').map((r) => new URL(r.url).pathname)).toEqual([
        `/api/v1/questions/${questionId}/run`,
      ])
    })
  })

  it('shows what changed between versions', async () => {
    mockApi(handlers)
    await renderApp(`/questions/${questionId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Show changes' }))
    expect(await screen.findByText('Changes since version 1')).toBeVisible()
    expect(screen.getByText('Revenue by region', { selector: 'dd' })).toBeVisible()
  })

  it('restores an earlier version against the current one', async () => {
    const fetchMock = mockApi({
      ...handlers,
      [`POST /api/v1/questions/${questionId}/versions/1/restore`]: () =>
        jsonResponse({ ...question, version: 3 }),
    })
    await renderApp(`/questions/${questionId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Restore this version' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'POST').filter((r) => r.url.includes('/restore'))).toHaveLength(1)
    })
    const restore = requests(fetchMock, 'POST').find((r) => r.url.includes('/restore'))
    const body = (await restore?.clone().json()) as Record<string, unknown>
    expect(body).toEqual({ currentVersion: 2 })
  })

  it('says so when the question is hidden or gone', async () => {
    mockApi({ [`GET /api/v1/questions/${questionId}`]: () => problemResponse(404, 'Not Found') })
    await renderApp(`/questions/${questionId}`)
    expect(await screen.findByText(/does not exist or you cannot see it/)).toBeVisible()
  })
})

describe('command palette search', () => {
  it('finds saved content on the server', async () => {
    const hit: SearchResult = {
      type: 'question',
      id: questionId,
      name: 'Revenue by region',
      description: '',
      collectionId: sales.id,
      collectionName: 'Sales reports',
      updatedAt: '2026-12-15T11:00:00Z',
    }
    const fetchMock = mockApi({
      'GET /api/v1/search': () => jsonResponse({ items: [hit] }),
      [`GET /api/v1/questions/${questionId}`]: () => jsonResponse(question),
      [`GET /api/v1/questions/${questionId}/versions`]: () => jsonResponse({ items: versions }),
    })
    await renderApp('/')
    const user = userEvent.setup()
    await user.keyboard('{Control>}k{/Control}')
    const dialog = await screen.findByRole('dialog', { name: 'Command palette' })
    await user.type(within(dialog).getByRole('combobox'), 'reven')
    const option = await within(dialog).findByRole('option', { name: /Revenue by region/ })
    expect(option).toHaveTextContent('in Sales reports')
    expect(
      fetchMock.mock.calls.some(
        ([r]) => new URL((r as Request).url).searchParams.get('q') === 'reven',
      ),
    ).toBe(true)
    await user.click(option)
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Revenue by region' }),
    ).toBeVisible()
  })
})
