// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const source = { id: '01940000-0000-7000-8000-000000000010', name: 'Warehouse', kind: 'postgres' }

const models = [
  {
    id: '01940000-0000-7000-8000-000000000030',
    version: 1,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    model: {
      name: 'orders',
      label: 'Orders',
      data_source: 'dw',
      dimensions: [{ name: 'status', label: 'Status', type: 'string' }],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
]

const result = {
  queryId: 'q1',
  columns: [
    { name: 'status', type: 'string' },
    { name: 'revenue', type: 'decimal' },
  ],
  data: [
    ['paid', 'refunded'],
    ['120.50', '8.00'],
  ],
  rowCount: 2,
  truncated: false,
  durationMs: 5,
}

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Q4 sales review',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const block = { id: 'b1', type: 'table', kind: 'vertical', x: 16, y: 16, w: 360, h: 220 }

function definition(queries: unknown[], blocks: unknown[] = [block]) {
  return {
    schemaVersion: 1,
    queries,
    reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks }],
  }
}

const semanticQuery = {
  id: 'q1',
  name: 'Revenue by status',
  query: {
    kind: 'semantic',
    measures: ['orders.revenue'],
    dimensions: [{ field: 'orders.status' }],
    limit: 1000,
  },
}

function setup(def: unknown) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    [`PUT /api/v1/documents/${id}`]: () => jsonResponse({ ...base, version: 3, definition: def }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'query.builder', 'query.sql'].map((key) => ({
          key,
          description: key,
        })),
      }),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(result),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'POST /api/v1/semantic/query': () => jsonResponse(result),
    'GET /api/v1/datasources': () => jsonResponse({ items: [source] }),
    'GET /api/v1/datasources/01940000-0000-7000-8000-000000000010/catalog': () =>
      jsonResponse({ tables: [] }),
    'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
    'POST /api/v1/queries': () => jsonResponse(result),
  })
}

async function firstOf(role: string, name: string): Promise<HTMLElement> {
  const [el] = await screen.findAllByRole(role, { name })
  if (!el) throw new Error(`no ${role} ${name}`)
  return el
}

const calls = (fetchMock: ReturnType<typeof mockApi>, method: string, path: string) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)

beforeEach(async () => {
  localStorage.clear()
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('document query panel', () => {
  it('adds a query, builds it visually, runs it and lists its objects', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([]))
    await renderApp(`/documents/${id}`)
    await user.click(await firstOf('button', 'Edit queries…'))

    const dialog = await screen.findByRole('dialog', { name: 'Queries' })
    expect(within(dialog).getByText('No queries yet')).toBeVisible()
    await user.click(within(dialog).getByRole('button', { name: 'Add query' }))
    expect(await within(dialog).findByRole('textbox', { name: 'Query name' })).toHaveValue(
      'Query 1',
    )

    await user.click(await within(dialog).findByRole('checkbox', { name: 'Revenue' }))
    await user.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Add a grouping…' }),
      'orders.status',
    )
    expect(await within(dialog).findByText('2 rows in 5 ms')).toBeVisible()
    // The quick result table, as in Explore.
    await user.click(within(dialog).getByRole('button', { name: /table/i }))
    expect(await within(dialog).findByRole('columnheader', { name: /revenue/i })).toBeVisible()
    expect(await axeViolations()).toEqual([])

    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    // Dimension and measure from the semantic result.
    expect(await screen.findByRole('button', { name: /^add status$/i })).toBeVisible()
    await user.click(await firstOf('tab', 'Measures'))
    expect(await screen.findByRole('button', { name: /^add revenue$/i })).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(1)
    })
    const body = (await calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)[0]?.json()) as {
      definition: { queries: { id: string; name: string; query: Record<string, unknown> }[] }
    }
    expect(body.definition.queries[0]).toMatchObject({
      id: 'q1',
      query: { kind: 'semantic', measures: ['orders.revenue'] },
    })
  })

  it('switches a query to SQL and back, runs SQL and persists it', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([semanticQuery]))
    await renderApp(`/documents/${id}`)
    await user.click(await firstOf('button', 'Edit queries…'))
    const dialog = await screen.findByRole('dialog', { name: 'Queries' })

    await user.click(within(dialog).getByRole('button', { name: 'SQL' }))
    expect(await within(dialog).findByLabelText('Data source')).toBeVisible()
    await user.click(within(dialog).getByRole('tab', { name: 'Snippets' }))
    await user.click(await within(dialog).findByRole('button', { name: 'Row count' }))
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    expect(await within(dialog).findByText('2 rows in 5 ms')).toBeVisible()
    expect(calls(fetchMock, 'POST', '/api/v1/queries')).toHaveLength(1)

    // The builder query is kept while SQL is chosen.
    await user.click(within(dialog).getByRole('button', { name: 'Visual builder' }))
    expect(await within(dialog).findByRole('checkbox', { name: 'Revenue' })).toBeChecked()
  })

  it('renames, duplicates and deletes queries', async () => {
    const user = userEvent.setup()
    setup(definition([semanticQuery]))
    await renderApp(`/documents/${id}`)
    await user.click(await firstOf('button', 'Edit queries…'))
    const dialog = await screen.findByRole('dialog', { name: 'Queries' })

    const name = within(dialog).getByRole('textbox', { name: 'Query name' })
    await user.clear(name)
    await user.type(name, 'Sales')
    await user.tab()
    expect(await within(dialog).findByRole('button', { name: 'Duplicate Sales' })).toBeVisible()

    await user.click(within(dialog).getByRole('button', { name: 'Duplicate Sales' }))
    expect(await within(dialog).findByRole('button', { name: 'Delete Sales (copy)' })).toBeVisible()
    await user.click(within(dialog).getByRole('button', { name: 'Delete Sales (copy)' }))
    await waitFor(() => {
      expect(
        within(dialog).queryByRole('button', { name: 'Delete Sales (copy)' }),
      ).not.toBeInTheDocument()
    })
    expect(within(dialog).getByRole('button', { name: 'Delete Sales' })).toBeVisible()
  })

  it('assigns an object to the selected block by tap and renders real data', async () => {
    const user = userEvent.setup()
    setup(definition([semanticQuery]))
    await renderApp(`/documents/${id}`)
    await screen.findByTestId('block-b1')
    // A tap with no block selected explains what to do.
    await user.click(await screen.findByRole('button', { name: /^add status$/i }))
    expect(await screen.findByText('Select a table, chart or number block first.')).toBeVisible()

    await user.click(screen.getByTestId('block-b1'))
    await user.click(screen.getByRole('button', { name: /^add status$/i }))
    await user.click(await firstOf('tab', 'Measures'))
    await user.click(await screen.findByRole('button', { name: /^add revenue$/i }))

    const assignment = await firstOf('group', 'Data assignment')
    expect(within(assignment).getByText(/^status$/i)).toBeVisible()
    expect(within(assignment).getByText(/^revenue$/i)).toBeVisible()
    // The block shows the query's real rows through the table visualisation.
    expect(
      await within(screen.getByTestId('block-b1')).findByRole('columnheader', { name: /revenue/i }),
    ).toBeVisible()

    await user.click(screen.getByRole('button', { name: /^remove status$/i }))
    expect(screen.queryByRole('button', { name: /^remove status$/i })).not.toBeInTheDocument()
  })

  it('refreshes every query from the top bar', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(
      definition(
        [semanticQuery],
        [{ ...block, queryId: 'q1', assignment: { fields: ['status'] } }],
      ),
    )
    await renderApp(`/documents/${id}`)
    await within(await screen.findByTestId('block-b1')).findByRole('columnheader', {
      name: /status/i,
    })
    const runPath = `/api/v1/documents/${id}/queries/q1/run`
    const before = calls(fetchMock, 'POST', runPath).length
    await user.click(screen.getByRole('button', { name: 'Refresh' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath).length).toBeGreaterThan(before)
    })
  })

  it('lets a viewer see a saved document run through the document endpoint only', async () => {
    const fetchMock = setup(
      definition(
        [semanticQuery],
        [{ ...block, queryId: 'q1', assignment: { fields: ['status'] } }],
      ),
    )
    // A viewer holds neither query.builder nor query.sql.
    fetchMock.mockClear()
    const impl = fetchMock.getMockImplementation()
    fetchMock.mockImplementation(async (input, init) => {
      const request = input instanceof Request ? input : new Request(String(input), init)
      const { pathname } = new URL(request.url)
      if (pathname === '/api/v1/permissions/mine') {
        return jsonResponse({ permissions: [{ key: 'content.read', description: 'Read' }] })
      }
      if (
        ['/api/v1/semantic/query', '/api/v1/queries', '/api/v1/semantic/models'].includes(pathname)
      ) {
        return jsonResponse({ type: 'about:blank', title: 'Forbidden', status: 403 }, 403)
      }
      return impl ? impl(input, init) : new Response(null, { status: 404 })
    })
    await renderApp(`/documents/${id}`)
    await within(await screen.findByTestId('block-b1')).findByRole('columnheader', {
      name: /status/i,
    })
    expect(calls(fetchMock, 'POST', `/api/v1/documents/${id}/queries/q1/run`)).toHaveLength(1)
    expect(calls(fetchMock, 'POST', '/api/v1/semantic/query')).toHaveLength(0)
    expect(calls(fetchMock, 'POST', '/api/v1/queries')).toHaveLength(0)
    expect(calls(fetchMock, 'GET', '/api/v1/semantic/models')).toHaveLength(0)
    expect(screen.queryByRole('button', { name: 'Edit queries…' })).not.toBeInTheDocument()
  })

  it('has no axe violations with the panel closed and a block showing data', async () => {
    setup(
      definition(
        [semanticQuery],
        [{ ...block, queryId: 'q1', assignment: { fields: ['status'] } }],
      ),
    )
    await renderApp(`/documents/${id}`)
    await within(await screen.findByTestId('block-b1')).findByRole('columnheader', {
      name: /status/i,
    })
    expect(await axeViolations()).toEqual([])
  })
})
