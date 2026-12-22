// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { newQuery } from '@/test/query-menu'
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
      dimensions: [
        { name: 'status', label: 'Status', type: 'string', description: 'Where the order is' },
        { name: 'created', label: 'Created', type: 'date' },
        { name: 'paid', label: 'Paid', type: 'boolean' },
        { name: 'qty', label: 'Quantity', type: 'integer' },
      ],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum', description: 'Sum of sales' }],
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

const definition = {
  schemaVersion: 1,
  queries: [],
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [] }],
}

function setup(cached = false) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition }),
    [`PUT /api/v1/documents/${id}`]: () => jsonResponse({ ...base, version: 3, definition }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder', 'query.sql'].map(
          (key) => ({
            key,
            description: key,
          }),
        ),
      }),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'POST /api/v1/semantic/query': () => jsonResponse({ ...result, cached }),
  })
}

// jsdom lays nothing out: tests say where elements are.
const rects = new WeakMap<Element, DOMRect>()
const at = (el: Element, left: number, top: number, width: number, height: number) => {
  rects.set(el, {
    left,
    top,
    width,
    height,
    right: left + width,
    bottom: top + height,
    x: left,
    y: top,
    toJSON: () => ({}),
  })
}
const mouse = { pointerType: 'mouse', pointerId: 1, button: 0 }
function drag(source: Element, to: { x: number; y: number }) {
  fireEvent.pointerDown(source, { ...mouse, clientX: 2, clientY: 2 })
  fireEvent.pointerMove(window, { ...mouse, clientX: 20, clientY: 20 })
  fireEvent.pointerMove(window, { ...mouse, clientX: to.x, clientY: to.y })
  fireEvent.pointerUp(window, { ...mouse, clientX: to.x, clientY: to.y })
}

const queryBodies = (fetchMock: ReturnType<typeof mockApi>) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === 'POST' && new URL(r.url).pathname === '/api/v1/semantic/query')

async function openPanel(cached = false) {
  const fetchMock = setup(cached)
  const user = userEvent.setup()
  await renderApp(`/documents/${id}`)
  const [open] = await screen.findAllByRole('button', { name: 'Edit queries…' })
  if (!open) throw new Error('no button')
  await user.click(open)
  const dialog = await screen.findByRole('dialog', { name: 'Queries' })
  await newQuery(user, dialog, 'Add query')
  await within(dialog).findByTestId('query-designer')
  return { user, dialog, fetchMock }
}

beforeEach(async () => {
  localStorage.clear()
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    return (
      rects.get(this) ?? {
        left: 0,
        top: 0,
        width: 0,
        height: 0,
        right: 0,
        bottom: 0,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      }
    )
  })
  await changeLanguage('en')
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('document query panel designer', () => {
  it('groups the objects of the model and searches them', async () => {
    const { user, dialog } = await openPanel()
    const tree = within(dialog).getByTestId('object-tree')
    for (const group of ['Dimensions', 'Time', 'Measures']) {
      expect(within(tree).getByText(group)).toBeVisible()
    }
    await user.type(within(dialog).getByRole('searchbox', { name: 'Find an object' }), 'sum of')
    expect(within(tree).getByText('Revenue')).toBeVisible()
    expect(within(tree).queryByText('Status')).not.toBeInTheDocument()
    // The description is behind a button, not behind hover.
    await user.click(within(tree).getByRole('button', { name: 'About Revenue' }))
    expect(within(tree).getAllByText('Sum of sales').length).toBeGreaterThan(0)
  })

  it('drops objects on Result objects and Query filters, and stores them', async () => {
    const { user, dialog, fetchMock } = await openPanel()
    at(within(dialog).getByTestId('result-zone'), 400, 100, 400, 200)
    at(within(dialog).getByTestId('filter-zone'), 400, 400, 400, 200)

    drag(within(dialog).getByTestId('object-orders.status'), { x: 500, y: 150 })
    drag(within(dialog).getByTestId('object-orders.revenue'), { x: 500, y: 150 })
    const results = within(dialog).getByRole('list', { name: 'Result objects' })
    expect(
      within(results)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual([expect.stringContaining('Status'), expect.stringContaining('Revenue')])
    expect(within(results).getByRole('img', { name: 'Measure' })).toBeVisible()

    drag(within(dialog).getByTestId('object-orders.qty'), { x: 500, y: 450 })
    const filters = within(dialog).getByRole('list', { name: 'Query filters' })
    expect(within(filters).getByText('Quantity')).toBeVisible()

    // Operator and typed values.
    const op = within(filters).getByRole('combobox', { name: 'Condition for Quantity' })
    expect(within(op).getByRole('option', { name: 'is not between' })).toBeEnabled()
    await user.selectOptions(op, 'between')
    await user.type(within(filters).getByRole('spinbutton', { name: 'From, Quantity' }), '5')
    await user.type(within(filters).getByRole('spinbutton', { name: 'To, Quantity' }), '9')
    await waitFor(() => {
      expect(queryBodies(fetchMock).length).toBeGreaterThan(0)
    })
    await waitFor(async () => {
      const last = queryBodies(fetchMock).at(-1)
      const body = (await last?.clone().json()) as { query: Record<string, unknown> }
      expect(body.query).toMatchObject({
        measures: ['orders.revenue'],
        filters: [{ field: 'orders.qty', op: 'between', values: [5, 9] }],
        limit: 1000,
      })
    })
    expect(await axeViolations()).toEqual([])

    await user.click(within(filters).getByRole('button', { name: 'Remove the filter on Quantity' }))
    expect(within(dialog).queryByRole('list', { name: 'Query filters' })).not.toBeInTheDocument()
  })

  it('adds with the buttons, reorders, removes and edits list values', async () => {
    const { user, dialog } = await openPanel()
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Status to results' }))
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Quantity to results' }))
    expect(within(dialog).getByRole('checkbox', { name: 'Add Status to results' })).toBeChecked()
    await user.click(within(dialog).getByRole('button', { name: 'Move Quantity earlier' }))
    const results = within(dialog).getByRole('list', { name: 'Result objects' })
    expect(within(results).getAllByRole('listitem')[0]).toHaveTextContent('Quantity')
    await user.click(
      within(dialog).getByRole('button', { name: 'Remove Quantity from the result objects' }),
    )
    expect(within(results).getAllByRole('listitem')).toHaveLength(1)

    await user.click(within(dialog).getByRole('button', { name: 'Add Status as filter' }))
    const filters = within(dialog).getByRole('list', { name: 'Query filters' })
    await user.selectOptions(
      within(filters).getByRole('combobox', { name: 'Condition for Status' }),
      'in',
    )
    const add = within(filters).getByRole('textbox', { name: 'Add a value for Status' })
    await user.type(add, 'paid{enter}')
    await user.type(add, 'open, late,')
    for (const v of ['paid', 'open', 'late']) {
      expect(within(filters).getByText(v)).toBeVisible()
    }
    await user.click(within(filters).getByRole('button', { name: 'Remove open' }))
    expect(within(filters).queryByText('open')).not.toBeInTheDocument()

    // Dates and booleans have their own inputs.
    await user.click(within(dialog).getByRole('button', { name: 'Add Created as filter' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add Paid as filter' }))
    expect(within(filters).getByLabelText('Value for Created')).toHaveAttribute('type', 'date')
    expect(within(filters).getByRole('combobox', { name: 'Value for Paid' })).toHaveValue('true')
    await user.selectOptions(
      within(filters).getByRole('combobox', { name: 'Condition for Created' }),
      'is_null',
    )
    expect(within(filters).getByText('No value needed')).toBeVisible()
  })

  it('shows the result by itself and runs it again when the row limit changes', async () => {
    const { user, dialog, fetchMock } = await openPanel(true)
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Status to results' }))
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Revenue to results' }))

    const preview = await within(dialog).findByTestId('preview-table')
    expect(await within(preview).findByRole('columnheader', { name: /revenue/i })).toBeVisible()
    expect(within(dialog).getByTestId('run-summary')).toHaveTextContent('2 rows in 5 ms')
    expect(within(dialog).getByTestId('run-summary')).toHaveTextContent('Cached')
    expect(within(dialog).queryByRole('button', { name: 'Run query' })).not.toBeInTheDocument()

    await user.click(within(dialog).getByText('Advanced'))
    expect(within(dialog).getByText('The server returns at most 10,000 rows.')).toBeVisible()
    const limit = within(dialog).getByRole('spinbutton', { name: 'Maximum rows' })
    await user.clear(limit)
    await user.type(limit, '250')
    const limits = async () => {
      const bodies = await Promise.all(queryBodies(fetchMock).map((r) => r.clone().json()))
      return bodies.map((b: { query: { limit: number } }) => b.query.limit)
    }
    await waitFor(async () => {
      expect((await limits()).at(-1)).toBe(250)
    })
    // Typing does not send a query per keystroke.
    expect(await limits()).not.toContain(2)
    // Distinct is offered, but not used while the query has measures.
    expect(within(dialog).getByRole('checkbox', { name: 'Distinct rows only' })).toBeEnabled()
    expect(within(dialog).getByText(/already group the rows/)).toBeVisible()
    expect(await axeViolations()).toEqual([])
  })

  it('adds a filter from the list and unticks a field again', async () => {
    const { user, dialog } = await openPanel()
    await user.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Add filter' }),
      'orders.status',
    )
    const filters = within(dialog).getByRole('list', { name: 'Query filters' })
    expect(within(filters).getByText('Status')).toBeVisible()

    const tick = within(dialog).getByRole('checkbox', { name: 'Add Revenue to results' })
    await user.click(tick)
    expect(within(dialog).getByRole('list', { name: 'Result objects' })).toBeVisible()
    await user.click(tick)
    expect(tick).not.toBeChecked()
    expect(within(dialog).queryByRole('list', { name: 'Result objects' })).not.toBeInTheDocument()
  })

  it('groups filters as Any of / All of, with drag and tap, and stores them as where', async () => {
    const { user, dialog, fetchMock } = await openPanel()
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Revenue to results' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add Status as filter' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add Quantity as filter' }))

    // No group yet, so no "Move to" control either.
    expect(within(dialog).queryByRole('combobox', { name: /Move the filter on/ })).toBeNull()
    await user.click(within(dialog).getByText('Advanced'))
    await user.click(within(dialog).getByRole('button', { name: 'Add an “Any of” group' }))
    expect(await within(dialog).findByRole('group', { name: 'Any of 1' })).toBeVisible()

    // Tap: move the Quantity filter into the group.
    await user.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Move the filter on Quantity to' }),
      'Any of 1',
    )
    const group = within(dialog).getByRole('group', { name: 'Any of 1' })
    const groupBox = group.closest('li') as HTMLElement
    expect(within(groupBox).getByText('Quantity')).toBeVisible()

    // Drag: drop Created from the object tree into the group.
    at(within(dialog).getByTestId(/^group-zone-/), 400, 300, 400, 120)
    drag(within(dialog).getByTestId('object-orders.created'), { x: 500, y: 340 })
    expect(within(groupBox).getByText('Created')).toBeVisible()

    // Values: Status eq paid (top level); in the group, Quantity > 5 or Created is empty.
    await user.type(within(dialog).getByRole('textbox', { name: 'Value for Status' }), 'paid')
    await user.type(within(groupBox).getByRole('spinbutton', { name: 'Value for Quantity' }), '5')
    await user.selectOptions(
      within(groupBox).getByRole('combobox', { name: 'Condition for Quantity' }),
      'gt',
    )
    await user.selectOptions(
      within(groupBox).getByRole('combobox', { name: 'Condition for Created' }),
      'is_null',
    )
    // The group is a toggle, tap-sized, and can become All of.
    const any = within(groupBox).getByRole('button', { name: 'Any of' })
    expect(any).toHaveAttribute('aria-pressed', 'true')
    await waitFor(async () => {
      const last = queryBodies(fetchMock).at(-1)
      const body = (await last?.clone().json()) as { query: Record<string, unknown> }
      expect(body.query).toMatchObject({
        filters: [{ field: 'orders.status', op: 'eq', values: ['paid'] }],
        where: {
          op: 'or',
          filters: [
            { field: 'orders.qty', op: 'gt', values: [5] },
            { field: 'orders.created', op: 'is_null' },
          ],
        },
      })
    })
    await user.click(within(groupBox).getByRole('button', { name: 'All of' }))
    await waitFor(async () => {
      const last = queryBodies(fetchMock).at(-1)
      const body = (await last?.clone().json()) as { query: { where?: { op: string } } }
      expect(body.query.where?.op).toBe('and')
    })
    expect(await axeViolations()).toEqual([])

    // Removing the group removes its filters.
    await user.click(
      within(dialog).getByRole('button', { name: 'Remove All of 1 and its filters' }),
    )
    expect(within(dialog).queryByRole('group', { name: 'All of 1' })).toBeNull()
    const left = within(dialog).getByRole('list', { name: 'Query filters' })
    expect(within(left).queryByText('Quantity')).not.toBeInTheDocument()
    expect(within(left).getByText('Status')).toBeVisible()
  })

  it('limits nesting to three levels', async () => {
    const { user, dialog } = await openPanel()
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Status to results' }))
    await user.click(within(dialog).getByText('Advanced'))
    await user.click(within(dialog).getByRole('button', { name: 'Add an “All of” group' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add a group inside All of 1' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add a group inside Any of 1' }))
    expect(within(dialog).getByRole('group', { name: 'Any of 2' })).toBeVisible()
    expect(
      within(dialog).queryByRole('button', { name: 'Add a group inside Any of 2' }),
    ).not.toBeInTheDocument()
  })

  it('offers ends with, and stores the distinct toggle for a dimension-only query', async () => {
    const { user, dialog, fetchMock } = await openPanel()
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Status to results' }))
    await user.click(within(dialog).getByText('Advanced'))
    const distinct = within(dialog).getByRole('checkbox', { name: 'Distinct rows only' })
    expect(distinct).not.toBeChecked()
    await user.click(distinct)
    await user.click(within(dialog).getByRole('button', { name: 'Add Status as filter' }))
    const op = within(dialog).getByRole('combobox', { name: 'Condition for Status' })
    await user.selectOptions(op, 'ends_with')
    await user.type(within(dialog).getByRole('textbox', { name: 'Value for Status' }), 'ed')
    await waitFor(async () => {
      const last = queryBodies(fetchMock).at(-1)
      const body = (await last?.clone().json()) as { query: Record<string, unknown> }
      expect(body.query).toMatchObject({
        distinct: true,
        filters: [{ field: 'orders.status', op: 'ends_with', values: ['ed'] }],
      })
    })
    // With a measure, distinct is not sent: the server would refuse it.
    await user.click(within(dialog).getByRole('checkbox', { name: 'Add Revenue to results' }))
    await waitFor(async () => {
      const last = queryBodies(fetchMock).at(-1)
      const body = (await last?.clone().json()) as { query: Record<string, unknown> }
      expect(body.query.measures).toEqual(['orders.revenue'])
      expect(body.query.distinct).toBeUndefined()
    })
    expect(await axeViolations()).toEqual([])
  })
})
