// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000e1'

const models = [
  {
    id: '01940000-0000-7000-8000-000000000051',
    version: 1,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    model: {
      name: 'orders',
      label: 'Orders',
      data_source: 'dw',
      dimensions: [
        { name: 'status', label: 'Status', type: 'string' },
        { name: 'qty', label: 'Quantity', type: 'integer' },
      ],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
]

const result = {
  queryId: 'fq',
  columns: [{ name: 'orders.status', type: 'string' }],
  data: [['paid', 'refunded']],
  rowCount: 2,
  truncated: false,
  durationMs: 5,
}

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Filtered',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const paid = {
  id: 'q1',
  name: 'Paid statuses',
  query: {
    kind: 'semantic',
    dimensions: [{ field: 'orders.status' }],
    measures: ['orders.revenue'],
    filters: [{ field: 'orders.qty', op: 'gte', values: [5] }],
  },
}
const outer = (filter: Record<string, unknown>) => ({
  id: 'q2',
  name: 'Orders',
  query: {
    kind: 'semantic',
    dimensions: [{ field: 'orders.status' }],
    measures: ['orders.revenue'],
    filters: [{ field: 'orders.qty', op: 'gte', values: [1] }, filter],
  },
})
const sql = {
  id: 'q3',
  name: 'Statement',
  query: { kind: 'sql', dataSourceId: '01940000-0000-7000-8000-000000000010', sql: 'select 1' },
}
const combined = {
  id: 'q4',
  name: 'Both',
  query: { kind: 'combine', op: 'union', left: 'q1', right: 'q1' },
}
const stored = { field: 'orders.status', op: 'in_query', query: 'q1', column: 'orders.status' }

const definition = (queries: unknown[]) => ({
  schemaVersion: 1,
  queries,
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [] }],
})

function setup(def: unknown) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    [`PUT /api/v1/documents/${id}`]: () => jsonResponse({ ...base, version: 3, definition: def }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder'].map((key) => ({
          key,
          description: key,
        })),
      }),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'POST /api/v1/semantic/query': () => jsonResponse(result),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(result),
    [`POST /api/v1/documents/${id}/queries/q2/run`]: () => jsonResponse(result),
    'GET /api/v1/datasources': () => jsonResponse({ items: [] }),
  })
}

const calls = (fetchMock: ReturnType<typeof mockApi>, method: string, path: string) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)

/** The last filter row of the open query designer. */
function lastFilterRow(dialog: HTMLElement): HTMLElement {
  const row = within(dialog)
    .getAllByTestId(/^filter-[0-9a-f-]{36}$/)
    .at(-1)
  if (!row) throw new Error('no filter row')
  return row
}

async function openQuery(user: ReturnType<typeof userEvent.setup>, name: string) {
  const [edit] = await screen.findAllByRole('button', { name: 'Edit queries…' })
  if (!edit) throw new Error('no edit button')
  await user.click(edit)
  const dialog = await screen.findByRole('dialog', { name: 'Queries' })
  await user.click(within(dialog).getByRole('button', { name }))
  await within(dialog).findByTestId('query-designer')
  return dialog
}

beforeEach(async () => {
  localStorage.clear()
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('filter on the result of another query', () => {
  it('shows the stored filter, offers only fitting queries, and keeps the shape when saved', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([paid, outer(stored), sql, combined]))
    await renderApp(`/documents/${id}`)
    const dialog = await openQuery(user, 'Orders')

    const row = within(dialog).getByTestId('query-filters')
    expect(within(row).getByRole('combobox', { name: 'Value of Status' })).toHaveValue('query')
    const query = within(row).getByRole('combobox', {
      name: 'Query that supplies the values for Status',
    })
    expect(query).toHaveValue('q1')
    // Another semantic query only: not itself, not SQL, not a combination.
    expect(
      within(query)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Paid statuses'])
    const column = within(row).getByRole('combobox', { name: 'Column of that query for Status' })
    expect(column).toHaveValue('orders.status')
    expect(
      within(column)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['First column', 'orders.status', 'orders.revenue'])
    // No typed values next to it; the operator is the list operator.
    expect(within(row).getByRole('combobox', { name: 'Condition for Status' })).toHaveValue('in')
    expect(within(row).queryByRole('textbox')).not.toBeInTheDocument()
    expect(await axeViolations()).toEqual([])

    // The ad hoc preview runs without the filter and says so.
    expect(within(dialog).getByTestId('filter-query-note')).toHaveTextContent(/after saving/)
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', '/api/v1/semantic/query').length).toBeGreaterThan(0)
    })
    for (const r of calls(fetchMock, 'POST', '/api/v1/semantic/query')) {
      const text = JSON.stringify(await r.clone().json())
      expect(text).not.toContain('in_query')
      expect(text).toContain('orders.qty')
    }

    // The not-in variant, and the first column, are stored in the same shape.
    await user.selectOptions(
      within(row).getByRole('combobox', { name: 'Condition for Status' }),
      'not_in',
    )
    await user.selectOptions(column, 'First column')
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(1)
    })
    const body = (await calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)[0]?.json()) as {
      definition: { queries: { id: string; query: { filters: unknown[] } }[] }
    }
    expect(body.definition.queries.find((q) => q.id === 'q2')?.query.filters).toEqual([
      { field: 'orders.qty', op: 'gte', values: [1] },
      { field: 'orders.status', op: 'not_in_query', query: 'q1' },
    ])
  })

  it('turns a list filter into a filter on another query with a 44 px source control', async () => {
    const user = userEvent.setup()
    setup(definition([paid, outer({ field: 'orders.status', op: 'in', values: ['paid'] })]))
    await renderApp(`/documents/${id}`)
    const dialog = await openQuery(user, 'Orders')
    const row = within(dialog).getByTestId('query-filters')
    const source = within(row).getByRole('combobox', { name: 'Value of Status' })
    expect(source).toHaveValue('fixed')
    expect(
      within(source).getByRole('option', { name: 'Value is in the result of a query…' }),
    ).toBeVisible()
    await user.selectOptions(source, 'query')
    expect(
      within(row).getByRole('combobox', { name: 'Query that supplies the values for Status' }),
    ).toHaveValue('q1')
    // Typed values are gone; a note says the list is read when the document runs.
    expect(within(row).queryByRole('textbox')).not.toBeInTheDocument()
    expect(within(row).getByText(/Runs with your own data access/)).toBeVisible()
    for (const c of within(row).getAllByRole('combobox')) {
      expect(c.className).toMatch(/min-h-11|h-11/)
    }
    expect(await axeViolations()).toEqual([])

    // Back to typed values; an operator that is no list drops the source as well.
    await user.selectOptions(source, 'fixed')
    expect(within(row).queryByRole('combobox', { name: /Query that supplies/ })).toBeNull()
    await user.selectOptions(source, 'query')
    await user.selectOptions(
      within(row).getByRole('combobox', { name: 'Condition for Status' }),
      'eq',
    )
    expect(within(row).queryByRole('combobox', { name: /Query that supplies/ })).toBeNull()
  })

  it('does not offer the source when there is no other semantic query', async () => {
    const user = userEvent.setup()
    setup(definition([outer({ field: 'orders.status', op: 'in', values: ['paid'] }), sql]))
    await renderApp(`/documents/${id}`)
    const dialog = await openQuery(user, 'Orders')
    const row = within(dialog).getByTestId('query-filters')
    const source = within(row).getByRole('combobox', { name: 'Value of Status' })
    expect(within(source).queryByRole('option', { name: /result of a query/ })).toBeNull()
  })

  it('removes a filter on a query together with that query', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([paid, outer(stored)]))
    await renderApp(`/documents/${id}`)
    const [edit] = await screen.findAllByRole('button', { name: 'Edit queries…' })
    if (!edit) throw new Error('no edit button')
    await user.click(edit)
    const dialog = await screen.findByRole('dialog', { name: 'Queries' })
    await user.click(within(dialog).getByRole('button', { name: 'Delete Paid statuses' }))
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(1)
    })
    const body = (await calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)[0]?.json()) as {
      definition: { queries: { id: string; query: { filters: unknown[] } }[] }
    }
    expect(body.definition.queries).toHaveLength(1)
    expect(body.definition.queries[0]?.query.filters).toEqual([
      { field: 'orders.qty', op: 'gte', values: [1] },
    ])
  })

  it('compares a field with the result of a query, stores cmp_query and runs ad hoc without it', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(
      definition([paid, outer({ field: 'orders.qty', op: 'eq', values: [3] }), sql]),
    )
    await renderApp(`/documents/${id}`)
    const dialog = await openQuery(user, 'Orders')
    const row = lastFilterRow(dialog)
    const source = within(row).getByRole('combobox', { name: 'Value of Quantity' })
    expect(source).toHaveValue('fixed')
    expect(
      within(source).getByRole('option', { name: 'Compare with the result of a query…' }),
    ).toBeVisible()
    await user.selectOptions(source, 'compare')
    expect(source).toHaveValue('compare')
    const query = within(row).getByRole('combobox', {
      name: 'Query that supplies the values for Quantity',
    })
    expect(query).toHaveValue('q1')
    expect(within(row).queryByRole('textbox')).not.toBeInTheDocument()
    expect(within(row).getByText(/exactly one row/)).toBeVisible()
    // The operator select offers the comparisons only.
    const op = within(row).getByRole('combobox', { name: 'Condition for Quantity' })
    expect(
      within(op)
        .getAllByRole('option')
        .map((o) => (o as HTMLOptionElement).value),
    ).toEqual(['eq', 'neq', 'gt', 'gte', 'lt', 'lte'])
    for (const c of within(row).getAllByRole('combobox')) {
      expect(c.className).toMatch(/min-h-11|h-11/)
    }
    await user.selectOptions(op, 'gt')
    await user.selectOptions(
      within(row).getByRole('combobox', { name: 'Column of that query for Quantity' }),
      'orders.revenue',
    )
    expect(await axeViolations()).toEqual([])
    expect(within(dialog).getByTestId('filter-query-note')).toHaveTextContent(/after saving/)
    await waitFor(() => {
      for (const r of calls(fetchMock, 'POST', '/api/v1/semantic/query')) {
        expect(r).toBeDefined()
      }
    })
    for (const r of calls(fetchMock, 'POST', '/api/v1/semantic/query')) {
      expect(JSON.stringify(await r.clone().json())).not.toContain('cmp_query')
    }
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(1)
    })
    const body = (await calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)[0]?.json()) as {
      definition: { queries: { id: string; query: { filters: unknown[] } }[] }
    }
    expect(body.definition.queries.find((q) => q.id === 'q2')?.query.filters).toEqual([
      { field: 'orders.qty', op: 'gte', values: [1] },
      { field: 'orders.qty', op: 'cmp_query', cmp: 'gt', query: 'q1', column: 'orders.revenue' },
    ])
  })

  it('shows a stored comparison with its operator', async () => {
    const user = userEvent.setup()
    setup(
      definition([paid, outer({ field: 'orders.qty', op: 'cmp_query', cmp: 'ne', query: 'q1' })]),
    )
    await renderApp(`/documents/${id}`)
    const dialog = await openQuery(user, 'Orders')
    const row = lastFilterRow(dialog)
    expect(within(row).getByRole('combobox', { name: 'Value of Quantity' })).toHaveValue('compare')
    expect(within(row).getByRole('combobox', { name: 'Condition for Quantity' })).toHaveValue('neq')
  })
})
