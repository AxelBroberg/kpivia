// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { newQuery } from '@/test/query-menu'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000c1'

const models = [
  {
    id: '01940000-0000-7000-8000-000000000041',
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
  queryId: 'cq',
  columns: [
    { name: 'orders.status', type: 'string' },
    { name: 'orders.revenue', type: 'decimal' },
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
  name: 'Combined',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const semantic = (filters: unknown[] = []) => ({
  kind: 'semantic',
  measures: ['orders.revenue'],
  dimensions: [{ field: 'orders.status' }],
  filters,
})
const q1 = { id: 'q1', name: 'Actual', query: semantic() }
const q2 = {
  id: 'q2',
  name: 'Plan',
  query: semantic([{ field: 'orders.status', op: 'eq', values: ['paid'] }]),
}
const q3 = {
  id: 'q3',
  name: 'Countries',
  query: { kind: 'semantic', measures: [], dimensions: [{ field: 'orders.country' }] },
}
const q4 = {
  id: 'q4',
  name: 'Statement',
  query: { kind: 'sql', dataSourceId: '01940000-0000-7000-8000-000000000010', sql: 'select 1' },
}
const cq = {
  id: 'cq',
  name: 'Actual and plan',
  query: { kind: 'combine', op: 'union', left: 'q1', right: 'q2' },
}
const block = { id: 'b1', type: 'table', kind: 'vertical', x: 16, y: 16, w: 360, h: 220 }

function definition(queries: unknown[], blocks: unknown[] = [block]) {
  return {
    schemaVersion: 1,
    queries,
    reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks }],
  }
}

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
    [`POST /api/v1/documents/${id}/queries/cq/run`]: () => jsonResponse(result),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(result),
    [`POST /api/v1/documents/${id}/queries/q2/run`]: () => jsonResponse(result),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'POST /api/v1/semantic/query': () => jsonResponse(result),
    'GET /api/v1/datasources': () => jsonResponse({ items: [] }),
  })
}

const calls = (fetchMock: ReturnType<typeof mockApi>, method: string, path: string) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)

async function openPanel(user: ReturnType<typeof userEvent.setup>) {
  const [edit] = await screen.findAllByRole('button', { name: 'Edit queries…' })
  if (!edit) throw new Error('no edit button')
  await user.click(edit)
  return screen.findByRole('dialog', { name: 'Queries' })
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

describe('combined queries in the query panel', () => {
  it('explains why it cannot combine when no two queries have the same columns', async () => {
    const user = userEvent.setup()
    setup(definition([q1, q3, q4]))
    await renderApp(`/documents/${id}`)
    const dialog = await openPanel(user)
    await user.click(within(dialog).getByRole('button', { name: 'New query' }))
    expect(await screen.findByRole('menuitem', { name: 'Combine queries…' })).toHaveAttribute(
      'aria-disabled',
      'true',
    )
    expect(screen.getByText(/needs two semantic queries/i)).toBeVisible()
  })

  it('creates a combined query: operation, two queries with the same columns, shared columns', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([q1, q2, q3, q4]))
    await renderApp(`/documents/${id}`)
    const panel = await openPanel(user)
    await newQuery(user, panel, 'Combine queries…')

    const dialog = await screen.findByRole('dialog', { name: 'Combine queries' })
    // The first pair that fits is chosen; the shared columns are listed.
    expect(within(dialog).getByRole('combobox', { name: 'First query' })).toHaveValue('q1')
    expect(within(dialog).getByRole('combobox', { name: 'Second query' })).toHaveValue('q2')
    const cols = within(within(dialog).getByTestId('combine-columns'))
    expect(cols.getByText('orders.status')).toBeVisible()
    expect(cols.getByText('orders.revenue')).toBeVisible()
    // Only queries with the same columns are offered as the second one; SQL never.
    const second = within(within(dialog).getByRole('combobox', { name: 'Second query' }))
    expect(second.queryByRole('option', { name: 'Countries' })).not.toBeInTheDocument()
    expect(second.queryByRole('option', { name: 'Statement' })).not.toBeInTheDocument()
    const first = within(within(dialog).getByRole('combobox', { name: 'First query' }))
    expect(first.queryByRole('option', { name: 'Statement' })).not.toBeInTheDocument()
    expect(await axeViolations()).toEqual([])

    await user.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Operation' }),
      'Minus: the rows of the first that are not in the second',
    )
    await user.click(within(dialog).getByRole('button', { name: 'Create combined query' }))

    // It is a query like any other: selected in the panel's list, and in the data list afterwards.
    expect(await within(panel).findByRole('textbox', { name: 'Query name' })).toHaveValue(
      'Actual and Plan',
    )
    expect(within(panel).getByRole('combobox', { name: 'Operation' })).toHaveValue('except')
    expect(within(panel).getByText(/Save the document to see/)).toBeVisible()
    expect(await axeViolations()).toEqual([])

    await user.click(within(panel).getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(1)
    })
    const body = (await calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)[0]?.json()) as {
      definition: { queries: { id: string; name: string; query: Record<string, unknown> }[] }
    }
    expect(body.definition.queries.at(-1)).toMatchObject({
      name: 'Actual and Plan',
      query: { kind: 'combine', op: 'except', left: 'q1', right: 'q2' },
    })
  })

  it('narrows the second query when the first changes, and re-validates an edited operand', async () => {
    const user = userEvent.setup()
    setup(definition([q1, q2, q3, cq]))
    await renderApp(`/documents/${id}`)
    const panel = await openPanel(user)

    // Open the saved combination: its form shows the current operands and columns.
    await user.click(within(panel).getByRole('button', { name: 'Actual and plan' }))
    const form = within(panel)
    expect(form.getByRole('combobox', { name: 'First query' })).toHaveValue('q1')
    expect(form.getByRole('combobox', { name: 'Second query' })).toHaveValue('q2')
    // It is not offered as its own operand.
    expect(
      within(form.getByRole('combobox', { name: 'First query' })).queryByRole('option', {
        name: 'Actual and plan',
      }),
    ).not.toBeInTheDocument()

    // Moving the first query to one with other columns clears the second.
    await user.selectOptions(form.getByRole('combobox', { name: 'First query' }), 'Countries')
    expect(form.getByRole('combobox', { name: 'Second query' })).toHaveValue('')
    expect(form.getByText('Choose two queries to combine.')).toBeVisible()

    // The combination now needs attention: the server would refuse to save it.
    expect(await form.findByRole('alert')).toHaveTextContent(/is missing/)
    expect(form.getAllByText('Needs attention').length).toBeGreaterThan(0)
    expect(await axeViolations()).toEqual([])
  })

  it('deletes a combined query together with an operand it uses', async () => {
    const user = userEvent.setup()
    setup(definition([q1, q2, cq]))
    await renderApp(`/documents/${id}`)
    const panel = await openPanel(user)
    await user.click(within(panel).getByRole('button', { name: 'Delete Plan' }))
    await waitFor(() => {
      expect(within(panel).queryByRole('button', { name: 'Delete Actual and plan' })).toBeNull()
    })
    expect(within(panel).getByRole('button', { name: 'Delete Actual' })).toBeVisible()
  })
})

describe('a block that uses a combined query', () => {
  it('runs it through the saved document, as the viewer, and shows its rows', async () => {
    const fetchMock = setup(
      definition(
        [q1, q2, cq],
        [{ ...block, queryId: 'cq', assignment: { fields: ['orders.status'] } }],
      ),
    )
    await renderApp(`/documents/${id}`)
    const table = await screen.findByTestId('block-b1')
    expect(await within(table).findByText('refunded')).toBeVisible()
    // Only the saved endpoint of the combination ran: no ad hoc query, no operand run of its own.
    expect(calls(fetchMock, 'POST', `/api/v1/documents/${id}/queries/cq/run`)).toHaveLength(1)
    expect(calls(fetchMock, 'POST', '/api/v1/semantic/query')).toHaveLength(0)
  })
})
