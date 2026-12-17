// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'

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

const block = {
  id: 'b1',
  type: 'table',
  kind: 'vertical',
  x: 16,
  y: 16,
  w: 360,
  h: 220,
  queryId: 'q1',
  assignment: { fields: ['status'] },
}

const query = {
  id: 'q1',
  name: 'Revenue by status',
  query: {
    kind: 'semantic',
    measures: ['orders.revenue'],
    dimensions: [{ field: 'orders.status' }],
    limit: 1000,
  },
}

const statusFilter = {
  id: 'f1',
  field: 'orders.status',
  op: 'in',
  type: 'text',
  control: 'multiselect',
  label: 'Status',
}

function definition(pageFilters: unknown[]) {
  return {
    schemaVersion: 1,
    queries: [query],
    reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [block], pageFilters }],
  }
}

function setup(def: unknown) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder'].map((key) => ({
          key,
          description: key,
        })),
      }),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(result),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'POST /api/v1/semantic/query': () => jsonResponse(result),
    'GET /api/v1/datasources': () => jsonResponse({ items: [] }),
    'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
  })
}

const runPath = `/api/v1/documents/${id}/queries/q1/run`
const calls = (fetchMock: ReturnType<typeof mockApi>, method: string, path: string) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)
const body = async (r: Request | undefined) => (r ? ((await r.clone().json()) as unknown) : null)

beforeEach(async () => {
  localStorage.clear()
  globalThis.history.replaceState(null, '', '/')
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('page filters and input controls', () => {
  it('runs the saved query for the tab, then again with the answer a reader gives, kept in the address', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([statusFilter]))
    globalThis.history.replaceState(null, '', '/?mode=read')
    await renderApp(`/documents/${id}?mode=read`)

    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    // Only the tab is named: the field and operator are the stored ones.
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({
      cache: 'use',
      reportId: 'r1',
    })
    const chip = await screen.findByRole('button', { name: /Status is one of All/ })
    await user.click(chip)
    const dialog = await screen.findByRole('dialog', { name: 'Page filters' })
    // The distinct values come from the model field.
    await user.click(await within(dialog).findByRole('checkbox', { name: 'paid' }))
    expect(await axeViolations()).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Apply' }))

    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(2)
    })
    expect(await body(calls(fetchMock, 'POST', runPath)[1])).toEqual({
      cache: 'use',
      reportId: 'r1',
      pageFilters: [{ id: 'f1', values: ['paid'] }],
    })
    expect(globalThis.location.search).toBe('?mode=read&f.f1=paid')
    expect(await screen.findByRole('button', { name: /Status is one of paid/ })).toBeVisible()
  })

  it('opens with the answer in the link and shows a fixed filter without a button', async () => {
    const fetchMock = setup(
      definition([
        statusFilter,
        { id: 'f2', field: 'orders.revenue', op: 'gte', type: 'number', value: [10], label: 'Big' },
      ]),
    )
    globalThis.history.replaceState(null, '', '/?mode=read&f.f1=paid&f.f1=open&f.f2=99')
    await renderApp(`/documents/${id}?mode=read&f.f1=paid&f.f1=open&f.f2=99`)
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    // The answer to the fixed filter in the link is not sent.
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({
      cache: 'use',
      reportId: 'r1',
      pageFilters: [{ id: 'f1', values: ['paid', 'open'] }],
    })
    expect(screen.getByRole('button', { name: /Status is one of paid, open/ })).toBeVisible()
    expect(screen.queryByRole('button', { name: /Big/ })).not.toBeInTheDocument()
    expect(screen.getByText('Big')).toBeVisible()
  })

  it('lets the author add a filter on a field of the document queries and shows it on the page', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([]))
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Filter' }))
    const dialog = await screen.findByRole('dialog', { name: 'Page filters' })
    expect(within(dialog).getByText('No filters on this page yet.')).toBeVisible()
    const add = within(dialog).getByRole('combobox', { name: 'Add a filter on a field' })
    await waitFor(() => {
      expect(within(add).getByRole('option', { name: 'Orders / Status' })).toBeInTheDocument()
    })
    await user.selectOptions(add, 'orders.status')
    const row = await within(dialog).findByTestId('page-filter-f1')
    await user.selectOptions(within(row).getByRole('combobox', { name: 'Condition' }), 'in')
    expect(within(row).getByRole('combobox', { name: 'Input control' })).toHaveValue('multiselect')
    expect(await axeViolations()).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    expect(await screen.findByRole('button', { name: /status is one of All/ })).toBeVisible()
    // Not saved yet, so the edited query runs ad hoc and nothing was sent as an answer.
    expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(0)
    expect(globalThis.location.search).toBe('')
  })

  it('lists no controls to a reader when every filter is fixed', async () => {
    const user = userEvent.setup()
    setup(
      definition([{ id: 'f2', field: 'orders.revenue', op: 'gte', type: 'number', value: [10] }]),
    )
    await renderApp(`/documents/${id}?mode=read`)
    expect(await screen.findByText(/revenue/)).toBeVisible()
    expect(screen.queryByRole('button', { name: /revenue/ })).not.toBeInTheDocument()
    expect(user).toBeDefined()
  })
  describe('scoped to a section', () => {
    const scopedDefinition = (pageFilters: unknown[]) => ({
      schemaVersion: 1,
      queries: [query],
      reports: [
        {
          id: 'r1',
          name: 'Overview',
          layout: 'canvas',
          sections: [{ id: 's1', dimension: 'status', queryId: 'q1' }],
          blocks: [{ ...block, sectionId: 's1' }],
          pageFilters,
        },
      ],
    })

    it('names the section to the server for the blocks inside it, and only when a filter is scoped to it', async () => {
      const fetchMock = setup(
        scopedDefinition([
          { ...statusFilter, id: 'f1', control: 'dropdown', op: 'eq', scope: { sectionId: 's1' } },
        ]),
      )
      globalThis.history.replaceState(null, '', '/?mode=read&f.f1=paid')
      await renderApp(`/documents/${id}?mode=read&f.f1=paid`)
      await waitFor(() => {
        expect(calls(fetchMock, 'POST', runPath).length).toBeGreaterThan(0)
      })
      // The section band and its block name the section; the data panel's own run is outside it.
      const bodies = await Promise.all(calls(fetchMock, 'POST', runPath).map((r) => body(r)))
      expect(bodies).toContainEqual({
        cache: 'use',
        reportId: 'r1',
        sectionId: 's1',
        pageFilters: [{ id: 'f1', values: ['paid'] }],
      })
      for (const b of bodies) {
        if ((b as { reportId?: string }).reportId) expect(b).toHaveProperty('sectionId', 's1')
      }
      expect(await screen.findByRole('button', { name: /Status is paid/ })).toHaveTextContent(
        'Section 1',
      )
    })

    it('does not name the section for a filter of the whole tab', async () => {
      const fetchMock = setup(scopedDefinition([statusFilter]))
      await renderApp(`/documents/${id}?mode=read`)
      await waitFor(() => {
        expect(calls(fetchMock, 'POST', runPath).length).toBeGreaterThan(0)
      })
      for (const r of calls(fetchMock, 'POST', runPath)) {
        expect(await body(r)).toEqual({ cache: 'use', reportId: 'r1' })
      }
    })

    it('lets the author choose where a filter applies', async () => {
      const user = userEvent.setup()
      setup(scopedDefinition([statusFilter]))
      await renderApp(`/documents/${id}`)
      await user.click(await screen.findByRole('button', { name: /Status is one of All/ }))
      const dialog = await screen.findByRole('dialog', { name: 'Page filters' })
      const row = await within(dialog).findByTestId('page-filter-f1')
      const applies = within(row).getByRole('combobox', { name: 'Applies to' })
      expect(applies).toHaveValue('')
      expect(within(applies).getByRole('option', { name: 'Whole tab' })).toBeInTheDocument()
      await user.selectOptions(applies, 's1')
      expect(applies).toHaveValue('s1')
      expect(await axeViolations()).toEqual([])
      await user.click(within(dialog).getByRole('button', { name: 'Done' }))
      expect(await screen.findByRole('button', { name: /Status is one of All/ })).toHaveTextContent(
        'Section 1',
      )
    })
  })
})

describe('values from a stored query', () => {
  const valuesQuery = {
    id: 'q2',
    name: 'Status list',
    query: { kind: 'sql', dataSourceId: '01940000-0000-7000-8000-0000000000aa', sql: 'SELECT 1' },
  }
  const queryFilter = { ...statusFilter, valuesQueryId: 'q2' }
  const withValues = (pageFilters: unknown[]) => ({
    ...definition(pageFilters),
    queries: [query, valuesQuery],
  })
  const valuesPath = `/api/v1/documents/${id}/page-filters/f1/values`
  const setupValues = (def: unknown) =>
    mockApi({
      [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
      'GET /api/v1/permissions/mine': () =>
        jsonResponse({
          permissions: ['content.read', 'content.create', 'query.builder'].map((key) => ({
            key,
            description: key,
          })),
        }),
      [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(result),
      [`POST ${valuesPath}`]: () =>
        jsonResponse({
          values: [
            { value: 'gold', label: 'Gold customers' },
            { value: 'silver', label: 'Silver customers' },
          ],
          truncated: true,
        }),
      'GET /api/v1/semantic/models': () => jsonResponse(models),
      'POST /api/v1/semantic/query': () => jsonResponse(result),
      'GET /api/v1/datasources': () => jsonResponse({ items: [] }),
      'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
    })

  it('asks the server for the choices, naming only the report, and answers with the chosen value', async () => {
    const user = userEvent.setup()
    const fetchMock = setupValues(withValues([queryFilter]))
    globalThis.history.replaceState(null, '', '/?mode=read')
    await renderApp(`/documents/${id}?mode=read`)
    await user.click(await screen.findByRole('button', { name: /Status is one of All/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Page filters' })
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Gold customers' }))
    expect(within(dialog).queryByRole('checkbox', { name: 'paid' })).not.toBeInTheDocument()
    expect(within(dialog).getByText('Showing the first 1000 values of the query.')).toBeVisible()
    expect(await axeViolations()).toEqual([])
    // The client names neither a query nor a field: they come from the saved document.
    const asked = calls(fetchMock, 'POST', valuesPath)
    expect(asked).toHaveLength(1)
    expect(await body(asked[0])).toEqual({ reportId: 'r1' })
    await user.click(within(dialog).getByRole('button', { name: 'Apply' }))
    await waitFor(() => {
      expect(globalThis.location.search).toBe('?mode=read&f.f1=gold')
    })
  })

  it('lets the author choose the query, and shows the field values with a note until it is saved', async () => {
    const user = userEvent.setup()
    const fetchMock = setupValues(withValues([statusFilter]))
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByRole('button', { name: /Status is one of All/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Page filters' })
    const row = await within(dialog).findByTestId('page-filter-f1')
    const select = within(row).getByRole('combobox', { name: 'Values from query' })
    expect(select).toHaveValue('')
    expect(within(select).getByRole('option', { name: /None/ })).toBeInTheDocument()
    await user.selectOptions(select, 'q2')
    expect(select).toHaveValue('q2')
    expect(await within(row).findByText(/once the document is saved/)).toBeVisible()
    // Not saved: nothing is asked of the server, the field's distinct values are listed.
    expect(await within(row).findByRole('checkbox', { name: 'paid' })).toBeVisible()
    expect(calls(fetchMock, 'POST', valuesPath)).toHaveLength(0)
    expect(await axeViolations()).toEqual([])
    await user.selectOptions(select, '')
    expect(within(row).queryByText(/once the document is saved/)).not.toBeInTheDocument()
  })

  it('offers the query only for a list control', async () => {
    const user = userEvent.setup()
    setupValues(withValues([{ ...statusFilter, control: undefined }]))
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByRole('button', { name: /Status is one of/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Page filters' })
    const row = await within(dialog).findByTestId('page-filter-f1')
    expect(within(row).queryByRole('combobox', { name: 'Values from query' })).toBeNull()
  })
})
