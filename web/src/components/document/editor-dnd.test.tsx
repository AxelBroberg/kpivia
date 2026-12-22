// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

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
      dimensions: [
        { name: 'status', label: 'Status', type: 'string' },
        { name: 'region', label: 'Region', type: 'string' },
      ],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
]

const result = {
  queryId: 'q1',
  columns: [
    { name: 'status', type: 'string', semantic: { role: 'dimension' } },
    { name: 'region', type: 'string', semantic: { role: 'dimension' } },
    { name: 'revenue', type: 'decimal', semantic: { role: 'measure' } },
  ],
  data: [
    ['paid', 'refunded'],
    ['north', 'south'],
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

const query = {
  id: 'q1',
  name: 'Revenue by status',
  query: {
    kind: 'semantic',
    measures: ['orders.revenue'],
    dimensions: [{ field: 'orders.status' }],
  },
}

const block = { id: 'b1', type: 'table', kind: 'vertical', x: 16, y: 16, w: 360, h: 220, z: 0 }

function definition(queries: unknown[], blocks: unknown[] = []) {
  return {
    schemaVersion: 1,
    queries,
    reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks }],
  }
}

function setup(def: unknown) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder', 'query.sql'].map(
          (key) => ({
            key,
            description: key,
          }),
        ),
      }),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(result),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'POST /api/v1/semantic/query': () => jsonResponse(result),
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

function must<T>(v: T | undefined): T {
  if (v === undefined) throw new Error('expected a value')
  return v
}

const mouse = { pointerType: 'mouse', pointerId: 1, button: 0 }

/** A real-looking drag: press, move past the threshold, move to the target, release. */
function drag(source: Element, to: { x: number; y: number }, release = true) {
  fireEvent.pointerDown(source, { ...mouse, clientX: 2, clientY: 2 })
  fireEvent.pointerMove(window, { ...mouse, clientX: 20, clientY: 20 })
  fireEvent.pointerMove(window, { ...mouse, clientX: to.x, clientY: to.y })
  if (release) fireEvent.pointerUp(window, { ...mouse, clientX: to.x, clientY: to.y })
}

const objectButton = async (name: string) =>
  must((await screen.findAllByRole('button', { name: new RegExp(`^add ${name}$`, 'i') }))[0])
const slotZone = (name: string) => screen.getByRole('group', { name })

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

describe('document editor drag and drop', () => {
  it('asks for data first, then for objects, on an empty page', async () => {
    const user = userEvent.setup()
    setup(definition([]))
    await renderApp(`/documents/${id}`)
    expect(await screen.findByText('Start by choosing data')).toBeVisible()
    await user.click(await screen.findByRole('button', { name: 'Choose data' }))
    expect(await screen.findByRole('dialog', { name: 'Queries' })).toBeVisible()
  })

  it('shows the drop hint once a query exists', async () => {
    setup(definition([query]))
    await renderApp(`/documents/${id}`)
    expect(await screen.findByText('Drop objects here')).toBeVisible()
    expect(screen.queryByText('Start by choosing data')).not.toBeInTheDocument()
  })

  it('drops a ribbon item on the page: an empty block at the drop point that says what to add', async () => {
    setup(definition([query]))
    await renderApp(`/documents/${id}`)
    await objectButton('status')
    const page = screen.getByTestId('document-page')
    at(page, 100, 100, 1000, 700)
    const column = within(screen.getByRole('toolbar', { name: 'Ribbon' })).getByRole('button', {
      name: 'Column',
    })

    drag(column, { x: 400, y: 300 })
    const created = await screen.findByTestId('block-b1')
    expect(created).toHaveStyle({ left: '304px', top: '200px' })
    expect(created).toHaveAccessibleName(/Column chart/)
    // Nothing is chosen for the user: the slots are empty and the block asks for data.
    expect(within(slotZone('Category')).queryByRole('listitem')).not.toBeInTheDocument()
    expect(within(slotZone('Values')).queryByRole('listitem')).not.toBeInTheDocument()
    expect(within(created).getByText('Drag a dimension and a measure here.')).toBeVisible()
    expect(screen.queryByTestId('drag-ghost')).not.toBeInTheDocument()
  })

  it('shows a ghost and highlights targets while dragging, and Escape cancels', async () => {
    setup(definition([query]))
    await renderApp(`/documents/${id}`)
    await objectButton('status')
    const page = screen.getByTestId('document-page')
    at(page, 100, 100, 1000, 700)
    const pie = within(screen.getByRole('toolbar', { name: 'Ribbon' })).getByRole('button', {
      name: 'Pie',
    })

    drag(pie, { x: 400, y: 300 }, false)
    expect(await screen.findByTestId('drag-ghost')).toHaveTextContent('Pie')
    expect(page.className).toMatch(/ring-primary/)
    fireEvent.keyDown(window, { key: 'Escape' })
    expect(screen.queryByTestId('drag-ghost')).not.toBeInTheDocument()
    fireEvent.pointerUp(window, { ...mouse, clientX: 400, clientY: 300 })
    expect(screen.queryByTestId('block-b1')).not.toBeInTheDocument()
  })

  it('a tap on a ribbon item still adds a block at the default place', async () => {
    const user = userEvent.setup()
    setup(definition([query]))
    await renderApp(`/documents/${id}`)
    await objectButton('status')
    await user.click(
      within(await screen.findByRole('toolbar', { name: 'Ribbon' })).getByRole('button', {
        name: 'Vertical',
      }),
    )
    const added = await screen.findByTestId('block-b1')
    expect(added).toHaveStyle({ left: '16px', top: '16px' })
    expect(within(added).getByText('Drag dimensions and measures here.')).toBeVisible()
    expect(within(added).queryByRole('columnheader')).not.toBeInTheDocument()
  })

  it('tells a reader, not to drag, when a block has no data yet', async () => {
    setup(definition([query], [block]))
    await renderApp(`/documents/${id}?mode=read`)
    const empty = await screen.findByTestId('block-b1')
    expect(within(empty).getByText('No data chosen yet.')).toBeVisible()
    expect(within(empty).queryByText('Drag dimensions and measures here.')).not.toBeInTheDocument()
  })

  it('drops an object on a block to add it', async () => {
    setup(definition([query], [block]))
    await renderApp(`/documents/${id}`)
    const target = await screen.findByTestId('block-b1')
    at(target, 100, 100, 360, 220)
    at(screen.getByTestId('document-page'), 0, 0, 1000, 700)

    await userEvent.click(await screen.findByRole('tab', { name: 'Measures' }))
    drag(await objectButton('revenue'), { x: 200, y: 200 })
    expect(await within(target).findByRole('columnheader', { name: /revenue/i })).toBeVisible()
  })

  it('drops an object on empty page space: a dimension makes a table, a measure a number', async () => {
    setup(definition([query]))
    await renderApp(`/documents/${id}`)
    const page = await screen.findByTestId('document-page')
    at(page, 0, 0, 1000, 700)

    drag(await objectButton('status'), { x: 200, y: 160 })
    const table = await screen.findByTestId('block-b1')
    expect(table).toHaveStyle({ left: '200px', top: '160px' })
    expect(await within(table).findByRole('columnheader', { name: /status/i })).toBeVisible()

    await userEvent.click(await screen.findByRole('tab', { name: 'Measures' }))
    drag(await objectButton('revenue'), { x: 600, y: 400 })
    const number = await screen.findByTestId('block-b2')
    expect(await within(number).findByTestId('number-value')).toHaveTextContent('129')
  })

  it('drops an object on a named slot and reorders items by drag', async () => {
    setup(definition([query], [{ ...block, kind: 'cross', type: 'table' }]))
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByTestId('block-b1'))
    const rows = slotZone('Rows')
    const values = slotZone('Values')
    at(rows, 1000, 100, 250, 120)
    at(slotZone('Columns'), 1000, 230, 250, 120)
    at(values, 1000, 360, 250, 120)
    at(screen.getByTestId('document-page'), 0, 0, 900, 700)
    at(screen.getByTestId('block-b1'), 16, 16, 360, 220)

    // A measure does not fit Rows: the drop misses and nothing changes.
    await user.click(await screen.findByRole('tab', { name: 'Measures' }))
    drag(await objectButton('revenue'), { x: 1100, y: 150 })
    expect(within(rows).queryByText(/^revenue$/i)).not.toBeInTheDocument()
    drag(await objectButton('revenue'), { x: 1100, y: 400 })
    expect(await within(values).findByText(/^revenue$/i)).toBeVisible()

    await user.click(await screen.findByRole('tab', { name: 'Dimensions' }))
    drag(await objectButton('status'), { x: 1100, y: 150 })
    drag(await objectButton('region'), { x: 1100, y: 160 })
    const items = within(rows).getAllByRole('listitem')
    expect(items.map((li) => li.textContent.toLowerCase())).toEqual(['status', 'region'])
    expect(within(rows).getByText('2')).toBeVisible()
    items.forEach((li, i) => {
      at(li, 1000, 130 + i * 44, 250, 44)
    })

    // Drag region above status.
    drag(must(items[1]), { x: 1100, y: 135 })
    await waitFor(() => {
      expect(
        within(rows)
          .getAllByRole('listitem')
          .map((li) => li.textContent.toLowerCase()),
      ).toEqual(['region', 'status'])
    })
    // The 44 px remove button takes an item out again.
    await user.click(within(rows).getByRole('button', { name: /^remove region$/i }))
    expect(
      within(rows)
        .getAllByRole('listitem')
        .map((li) => li.textContent.toLowerCase()),
    ).toEqual(['status'])
  })

  it('adds an object to a slot from its menu without dragging', async () => {
    const user = userEvent.setup()
    setup(definition([query], [{ ...block, type: 'chart', kind: 'column' }]))
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByTestId('block-b1'))
    await objectButton('status')
    await user.selectOptions(
      await screen.findByRole('combobox', { name: 'Add to Category' }),
      'status',
    )
    expect(within(slotZone('Category')).getByText(/^status$/i)).toBeVisible()
    // Measures are not offered for Category.
    expect(
      within(screen.getByRole('combobox', { name: 'Add to Category' })).queryByRole('option', {
        name: /^revenue$/i,
      }),
    ).not.toBeInTheDocument()
  })

  it('Turn into keeps the data assignment between table and chart kinds', async () => {
    const user = userEvent.setup()
    setup(
      definition(
        [query],
        [
          {
            ...block,
            type: 'chart',
            kind: 'column',
            queryId: 'q1',
            assignment: { category: ['status'], series: ['region'], values: ['revenue'] },
          },
        ],
      ),
    )
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByTestId('block-b1'))
    const select = await screen.findByRole('combobox', { name: 'Turn into' })

    await user.selectOptions(select, 'table:cross')
    expect(within(slotZone('Rows')).getByText(/^status$/i)).toBeVisible()
    expect(within(slotZone('Columns')).getByText(/^region$/i)).toBeVisible()
    expect(within(slotZone('Values')).getByText(/^revenue$/i)).toBeVisible()
    // The cross table shows real pivoted data.
    const cell = await within(screen.getByTestId('block-b1')).findByRole('columnheader', {
      name: 'north',
    })
    expect(cell).toBeVisible()

    await user.selectOptions(select, 'table:vertical')
    const columns = slotZone('Columns')
    expect(
      within(columns)
        .getAllByRole('listitem')
        .map((li) => li.textContent.toLowerCase()),
    ).toEqual(['status', 'region', 'revenue'])
    await user.selectOptions(select, 'chart:pie')
    expect(within(slotZone('Category')).getByText(/^status$/i)).toBeVisible()
    expect(within(slotZone('Values')).getByText(/^revenue$/i)).toBeVisible()
    await user.selectOptions(select, 'cell:number')
    expect(within(slotZone('Values')).getByText(/^revenue$/i)).toBeVisible()
    expect(
      await within(screen.getByTestId('block-b1')).findByTestId('number-value'),
    ).toHaveTextContent('129')
  })

  it('gives every cross table row dimension its own column', async () => {
    setup(
      definition(
        [query],
        [
          {
            ...block,
            kind: 'cross',
            queryId: 'q1',
            assignment: { rows: ['status', 'region'], values: ['revenue'] },
          },
        ],
      ),
    )
    await renderApp(`/documents/${id}`)
    const table = await screen.findByTestId('cross-table')
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map((h) => h.textContent.toLowerCase()),
    ).toEqual(['status', 'region', 'revenue'])
    expect(within(table).queryByText(/ \/ /)).toBeNull()
  })

  it('stacks a header row for every cross table column dimension', async () => {
    setup(
      definition(
        [query],
        [
          {
            ...block,
            kind: 'cross',
            queryId: 'q1',
            assignment: { columns: ['status', 'region'], values: ['revenue'] },
          },
        ],
      ),
    )
    await renderApp(`/documents/${id}`)
    const table = await screen.findByTestId('cross-table')
    const headerRows = Array.from(table.querySelectorAll('thead tr'), (tr) =>
      Array.from(tr.children, (th) => th.textContent.toLowerCase()),
    )
    expect(headerRows).toEqual([
      ['', 'paid', 'refunded', 'total'],
      ['north', 'south'],
    ])
  })

  it('renders horizontal and form tables with real data', async () => {
    const user = userEvent.setup()
    setup(
      definition(
        [query],
        [
          {
            ...block,
            kind: 'horizontal',
            queryId: 'q1',
            assignment: { fields: ['status', 'revenue'] },
          },
          {
            ...block,
            id: 'b2',
            kind: 'form',
            x: 400,
            queryId: 'q1',
            assignment: { fields: ['status', 'revenue'] },
          },
        ],
      ),
    )
    await renderApp(`/documents/${id}`)
    const horizontal = await screen.findByTestId('block-b1')
    expect(await within(horizontal).findByRole('rowheader', { name: /^status$/i })).toBeVisible()
    expect(within(horizontal).getByText('refunded')).toBeVisible()
    const form = screen.getByTestId('block-b2')
    expect(await within(form).findByText('paid')).toBeVisible()
    expect(within(form).queryByText('refunded')).not.toBeInTheDocument()
    await user.click(form)
  })

  it('drops an object on a column header to insert it there and drags headers to reorder', async () => {
    setup(
      definition(
        [query],
        [{ ...block, queryId: 'q1', assignment: { fields: ['status', 'revenue'] } }],
      ),
    )
    await renderApp(`/documents/${id}`)
    const target = await screen.findByTestId('block-b1')
    const status = await within(target).findByRole('columnheader', { name: /^status$/i })
    const revenue = within(target).getByRole('columnheader', { name: /^revenue$/i })
    at(screen.getByTestId('document-page'), 0, 0, 900, 700)
    at(target, 16, 16, 360, 220)
    at(status, 16, 16, 100, 44)
    at(revenue, 116, 16, 100, 44)

    // Left half of the first header: before it.
    drag(await objectButton('region'), { x: 30, y: 30 })
    await waitFor(() => {
      expect(
        within(target)
          .getAllByRole('columnheader')
          .map((h) => h.textContent.toLowerCase()),
      ).toEqual(['region', 'status', 'revenue'])
    })
    const [first, second, third] = within(target).getAllByRole('columnheader')
    at(must(first), 16, 16, 100, 44)
    at(must(second), 116, 16, 100, 44)
    at(must(third), 216, 16, 100, 44)
    // Drag revenue before region.
    drag(must(third), { x: 30, y: 30 })
    await waitFor(() => {
      expect(
        within(target)
          .getAllByRole('columnheader')
          .map((h) => h.textContent.toLowerCase()),
      ).toEqual(['revenue', 'region', 'status'])
    })
  })

  it('reorders the stack by dragging in the structure tree and deletes with a button', async () => {
    const user = userEvent.setup()
    setup(
      definition(
        [],
        [
          { ...block, id: 'b1', z: 0 },
          { ...block, id: 'b2', type: 'chart', kind: 'pie', z: 1 },
        ],
      ),
    )
    await renderApp(`/documents/${id}`)
    const tree = await screen.findByRole('list', { name: 'Document structure' })
    const rows = () =>
      within(tree)
        .getAllByRole('listitem')
        .filter((li) => li.querySelector(':scope > button[aria-label^="Delete"]'))
    const order = () => rows().map((li) => li.textContent.toLowerCase())
    expect(order()).toEqual(['vertical table (b1)', 'pie chart (b2)'])
    rows().forEach((li, i) => {
      at(li, 1000, 400 + i * 44, 280, 44)
    })
    drag(must(rows()[1]), { x: 1100, y: 405 })
    await waitFor(() => {
      expect(order()).toEqual(['pie chart (b2)', 'vertical table (b1)'])
    })
    expect(screen.getByTestId('block-b2')).toHaveStyle({ zIndex: '0' })

    await user.click(within(tree).getByRole('button', { name: 'Delete Pie chart (b2)' }))
    expect(screen.queryByTestId('block-b2')).not.toBeInTheDocument()
  })

  it('has no axe violations with slots, a block and the ribbon', async () => {
    setup(
      definition(
        [query],
        [
          {
            ...block,
            type: 'chart',
            kind: 'column',
            queryId: 'q1',
            assignment: { category: ['status'], values: ['revenue'] },
          },
        ],
      ),
    )
    await renderApp(`/documents/${id}`)
    await userEvent.click(await screen.findByTestId('block-b1'))
    await screen.findByRole('group', { name: 'Category' })
    expect(await axeViolations()).toEqual([])
  })

  it('works in Swedish', async () => {
    await changeLanguage('sv')
    setup(definition([]))
    await renderApp(`/documents/${id}`)
    expect(await screen.findByText('Börja med att välja data')).toBeVisible()
    await act(async () => {
      await changeLanguage('en')
    })
  })
})
