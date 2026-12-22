// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, screen, waitFor, within } from '@testing-library/react'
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

// Four rows: two statuses, two regions.
const result = {
  queryId: 'q1',
  columns: [
    { name: 'status', type: 'string', semantic: { role: 'dimension' } },
    { name: 'region', type: 'string', semantic: { role: 'dimension' } },
    { name: 'revenue', type: 'decimal', semantic: { role: 'measure' } },
  ],
  data: [
    ['paid', 'paid', 'refunded', 'refunded'],
    ['north', 'south', 'north', 'south'],
    ['120', '40', '8', '300'],
  ],
  rowCount: 4,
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
    dimensions: [{ field: 'orders.status' }, { field: 'orders.region' }],
  },
}

const table = {
  id: 'b1',
  type: 'table',
  kind: 'vertical',
  queryId: 'q1',
  x: 16,
  y: 16,
  w: 420,
  h: 220,
  z: 0,
  assignment: { fields: ['region', 'revenue'] },
}

const definition = (blocks: unknown[], sections?: unknown[]) => ({
  schemaVersion: 1,
  queries: [query],
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', sections, blocks }],
})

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
function must<T>(v: T | null | undefined): T {
  if (v === null || v === undefined) throw new Error('expected a value')
  return v
}

const mouse = { pointerType: 'mouse', pointerId: 1, button: 0 }
function drag(source: Element, to: { x: number; y: number }) {
  fireEvent.pointerDown(source, { ...mouse, clientX: 2, clientY: 2 })
  fireEvent.pointerMove(window, { ...mouse, clientX: 20, clientY: 20 })
  fireEvent.pointerMove(window, { ...mouse, clientX: to.x, clientY: to.y })
  fireEvent.pointerUp(window, { ...mouse, clientX: to.x, clientY: to.y })
}

/** The text of a column's cells in a block, in row order. */
const cells = (el: HTMLElement, column: number) =>
  within(el)
    .getAllByRole('row')
    .slice(1)
    .map((r) => within(r).getAllByRole('cell')[column]?.textContent ?? '')

const objectButton = async (name: string) =>
  must((await screen.findAllByRole('button', { name: new RegExp(`^add ${name}$`, 'i') }))[0])

beforeEach(async () => {
  globalThis.history.replaceState(null, '', '/')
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

describe('sorting in the document editor', () => {
  it('sorts from a column header menu with 44 px targets, several keys in order, and clears', async () => {
    const user = userEvent.setup()
    setup(definition([{ ...table, assignment: { fields: ['status', 'region', 'revenue'] } }]))
    await renderApp(`/documents/${id}`)
    const block = await screen.findByTestId('block-b1')
    await within(block).findByRole('columnheader', { name: /revenue/i })
    expect(cells(block, 2)).toEqual(['120', '40', '8', '300'])
    await user.click(within(block).getByRole('button', { name: 'Sort Revenue' }))
    const items = screen.getAllByRole('menuitem')
    expect(items.map((i) => i.textContent)).toEqual(['Ascending', 'Descending', 'Clear sort'])
    for (const item of items) expect(item.className).toMatch(/min-h-11/)
    expect(screen.getByRole('menuitem', { name: 'Clear sort' })).toHaveAttribute('data-disabled')
    await user.click(screen.getByRole('menuitem', { name: 'Descending' }))
    expect(cells(block, 2)).toEqual(['300', '120', '40', '8'])

    // A second sort is a tie-breaker: status first, then revenue descending inside it.
    await user.click(within(block).getByRole('button', { name: 'Sort Status' }))
    await user.click(screen.getByRole('menuitem', { name: 'Ascending' }))
    // Revenue was first, so it still leads; the second key shows its place.
    expect(cells(block, 2)).toEqual(['300', '120', '40', '8'])
    expect(within(block).getByRole('button', { name: 'Sort Status' })).toHaveTextContent('2')

    await user.click(within(block).getByRole('button', { name: 'Sort Revenue' }))
    await user.click(screen.getByRole('menuitem', { name: 'Clear sort' }))
    expect(cells(block, 0)).toEqual(['paid', 'paid', 'refunded', 'refunded'])
    expect(within(block).getByRole('button', { name: 'Sort Status' })).not.toHaveTextContent('2')
  })

  it('the ribbon Sort button opens the sort panel; sorts reorder, rank keeps the top N', async () => {
    const user = userEvent.setup()
    setup(definition([table]))
    await renderApp(`/documents/${id}`)
    const ribbon = within(await screen.findByRole('toolbar', { name: 'Ribbon' }))
    expect(ribbon.getByRole('button', { name: 'Sort' })).toBeDisabled()
    expect(ribbon.getByRole('group', { name: 'Analyse' })).toBeVisible()

    const block = await screen.findByTestId('block-b1')
    await within(block).findByRole('columnheader', { name: /revenue/i })
    await user.click(block)
    await user.click(ribbon.getByRole('button', { name: 'Sort' }))
    await waitFor(() => {
      expect(document.activeElement?.id).toBe('document-sort-panel')
    })

    await user.selectOptions(screen.getByRole('combobox', { name: 'Add a sort…' }), 'revenue')
    expect(cells(block, 1)).toEqual(['8', '40', '120', '300'])
    await user.selectOptions(screen.getByRole('combobox', { name: 'Direction of Revenue' }), 'desc')
    expect(cells(block, 1)).toEqual(['300', '120', '40', '8'])

    // Top 2 by revenue: first the two best regions with all their rows, then the two best rows.
    await user.selectOptions(screen.getByRole('combobox', { name: 'Ranking' }), 'top')
    await user.clear(screen.getByRole('spinbutton', { name: 'Values to keep' }))
    await user.type(screen.getByRole('spinbutton', { name: 'Values to keep' }), '1')
    expect(cells(block, 0)).toEqual(['south', 'south'])
    await user.selectOptions(screen.getByRole('combobox', { name: 'Rank by' }), 'rows')
    await user.clear(screen.getByRole('spinbutton', { name: 'Rows to keep' }))
    await user.type(screen.getByRole('spinbutton', { name: 'Rows to keep' }), '2')
    expect(cells(block, 1)).toEqual(['300', '120'])
    await user.selectOptions(screen.getByRole('combobox', { name: 'Ranking' }), 'bottom')
    expect(cells(block, 1)).toEqual(['40', '8'])
    await user.selectOptions(screen.getByRole('combobox', { name: 'Ranking' }), '')
    expect(cells(block, 1)).toHaveLength(4)

    await user.click(screen.getByRole('button', { name: 'Remove sort on Revenue' }))
    expect(cells(block, 0)).toEqual(['north', 'south', 'north', 'south'])
  })

  it('gathers what is under a threshold into Others', async () => {
    const user = userEvent.setup()
    setup(definition([table]))
    const { container } = await renderApp(`/documents/${id}`)
    const block = await screen.findByTestId('block-b1')
    await within(block).findByRole('columnheader', { name: /revenue/i })
    await user.click(block)

    await user.selectOptions(screen.getByRole('combobox', { name: 'Ranking' }), 'atLeast')
    await user.clear(screen.getByRole('spinbutton', { name: 'Smallest to keep' }))
    await user.type(screen.getByRole('spinbutton', { name: 'Smallest to keep' }), '200')
    expect(screen.getByRole('checkbox', { name: 'Group the rest as Others' })).toBeChecked()
    expect(cells(block, 0)).toEqual(['south', 'south', 'Others'])
    expect(cells(block, 1)).toEqual(['40', '300', '128'])
    expect(await axeViolations(container)).toEqual([])
  })

  it('has no accessibility violations with a sorted table and its panel', async () => {
    setup(definition([{ ...table, sorts: [{ field: 'revenue', dir: 'desc' }] }]))
    const { container } = await renderApp(`/documents/${id}`)
    const block = await screen.findByTestId('block-b1')
    await within(block).findByRole('columnheader', { name: /revenue/i })
    expect(await axeViolations(container)).toEqual([])
  })
})

describe('sections in the document editor', () => {
  const band = (extra: Record<string, unknown> = {}) => [
    { id: 's1', dimension: 'status', queryId: 'q1', ...extra },
  ]
  const inBand = { ...table, sectionId: 's1', y: 8 }

  const openSplit = async (user: ReturnType<typeof userEvent.setup>) => {
    await user.click(await screen.findByTestId('split-by'))
    return screen.findByRole('menu')
  }

  it('splits the report from the button: tables repeat, a title stays once', async () => {
    const user = userEvent.setup()
    const title = {
      id: 'b2',
      type: 'cell',
      kind: 'text',
      text: 'Sales',
      x: 16,
      y: 8,
      w: 200,
      h: 40,
    }
    setup(definition([title, { ...table, y: 64 }]))
    await renderApp(`/documents/${id}`)
    await objectButton('status')
    expect(screen.queryByTestId('section-strip')).not.toBeInTheDocument()

    const menu = await openSplit(user)
    await user.click(within(menu).getByRole('menuitemradio', { name: 'Status' }))
    const section = await screen.findByTestId('section-s1')
    expect(await within(section).findByRole('button', { name: 'paid' })).toBeVisible()
    expect(within(section).getByRole('button', { name: 'refunded' })).toBeVisible()
    expect(within(section).getAllByTestId('block-b1')).toHaveLength(2)
    expect(within(screen.getByTestId('page-header')).getByTestId('block-b2')).toBeVisible()
    expect(screen.getByTestId('split-by')).toHaveTextContent('Split by: Status')

    await user.click(within(await openSplit(user)).getByRole('menuitem', { name: "Don't split" }))
    expect(screen.queryByTestId('section-s1')).not.toBeInTheDocument()
    expect(within(screen.getByTestId('page-header')).getByTestId('block-b1')).toBeVisible()
  })

  it('orders the values and breaks pages from the menu', async () => {
    const user = userEvent.setup()
    setup(definition([inBand], band()))
    await renderApp(`/documents/${id}`)
    const section = await screen.findByTestId('section-s1')
    await within(section).findByRole('button', { name: 'refunded' })

    await user.click(
      within(await openSplit(user)).getByRole('menuitemradio', { name: 'Descending' }),
    )
    expect(
      within(screen.getByTestId('section-s1-first')).getByRole('button', { name: 'refunded' }),
    ).toBeVisible()
    await user.click(
      within(await openSplit(user)).getByRole('menuitemcheckbox', {
        name: 'New page for each value',
      }),
    )
    expect(screen.getByTestId('section-s1-first')).toHaveClass('break-before-page')
  })

  it('splits by a dimension dropped on the button; a measure does nothing', async () => {
    setup(definition([table]))
    await renderApp(`/documents/${id}`)
    const button = await screen.findByTestId('split-by')
    at(button, 700, 0, 120, 44)

    await userEvent.click(await screen.findByRole('tab', { name: 'Measures' }))
    drag(await objectButton('revenue'), { x: 750, y: 20 })
    expect(screen.queryByTestId('section-s1')).not.toBeInTheDocument()
    await userEvent.click(await screen.findByRole('tab', { name: 'Dimensions' }))
    drag(await objectButton('status'), { x: 750, y: 20 })
    expect(await screen.findByTestId('section-s1')).toBeVisible()
  })

  it('repeats the blocks for every value while designing, only the first editable', async () => {
    setup(definition([inBand], band()))
    await renderApp(`/documents/${id}`)
    const section = await screen.findByTestId('section-s1')
    const first = await screen.findByTestId('section-s1-first')
    const block = await within(first).findByTestId('block-b1')
    await within(block).findByRole('columnheader', { name: /revenue/i })
    expect(cells(block, 0)).toEqual(['north', 'south'])
    expect(cells(block, 1)).toEqual(['120', '40'])
    expect(within(section).getAllByTestId('section-s1-repeat')).toHaveLength(1)
  })

  it('draws every value in reading mode, one copy each, breaking pages', async () => {
    const user = userEvent.setup()
    setup(definition([inBand], band({ break: true })))
    await renderApp(`/documents/${id}`)
    await screen.findByTestId('section-s1')
    await user.click(screen.getByRole('button', { name: 'Reading' }))
    const repeats = await screen.findAllByTestId('section-s1-repeat')
    expect(repeats).toHaveLength(1)
    expect(within(must(repeats[0])).getByText('refunded')).toBeVisible()
    await waitFor(() => {
      expect(cells(within(must(repeats[0])).getByTestId('block-b1'), 1)).toEqual(['8', '300'])
    })
    expect(repeats[0]).toHaveClass('break-before-page')
    expect(screen.getByTestId('section-s1-first')).toHaveClass('break-before-page')
  })

  it('moves a block into a section by dragging it in the structure, and out onto the report', async () => {
    const user = userEvent.setup()
    setup(definition([{ ...table, x: 8, y: 8 }], band()))
    await renderApp(`/documents/${id}`)
    await screen.findByTestId('block-b1')
    const row = screen
      .getByRole('button', { name: /^Vertical table \(b1\)$/ })
      .closest('li') as HTMLElement
    const sectionRow = must(screen.getByRole('button', { name: 'Split by status' }).parentElement)
    const reportRow = must(screen.getByRole('button', { name: /^Report: Overview$/ }).parentElement)
    at(row, 1000, 400, 250, 44)
    at(sectionRow, 1000, 300, 250, 44)
    at(reportRow, 1000, 200, 250, 44)

    drag(row, { x: 1100, y: 320 })
    expect(
      await within(screen.getByTestId('section-s1-first')).findByTestId('block-b1'),
    ).toBeVisible()
    expect(within(screen.getByTestId('page-header')).queryByTestId('block-b1')).toBeNull()

    const moved = screen
      .getByRole('button', { name: /^Vertical table \(b1\)$/ })
      .closest('li') as HTMLElement
    at(moved, 1000, 400, 250, 44)
    drag(moved, { x: 1100, y: 220 })
    expect(await within(screen.getByTestId('page-header')).findByTestId('block-b1')).toBeVisible()

    // The select does the same without dragging.
    await user.click(screen.getByTestId('block-b1'))
    await user.selectOptions(screen.getByRole('combobox', { name: 'Repeats' }), 's1')
    expect(
      await within(screen.getByTestId('section-s1-first')).findByTestId('block-b1'),
    ).toBeVisible()
  })

  it('drops a ribbon item into a band: the new block belongs to the section', async () => {
    setup(definition([], band()))
    await renderApp(`/documents/${id}`)
    const section = await screen.findByTestId('section-s1')
    await objectButton('status')
    const content = must(section.querySelector<HTMLElement>('div > div:nth-child(2)'))
    at(section, 0, 200, 900, 300)
    at(content, 0, 244, 900, 256)
    at(screen.getByTestId('document-page'), 0, 0, 900, 700)
    const column = within(screen.getByRole('toolbar', { name: 'Ribbon' })).getByRole('button', {
      name: 'Column',
    })
    drag(column, { x: 200, y: 300 })
    const created = await within(screen.getByTestId('section-s1-first')).findByTestId('block-b1')
    expect(created).toHaveStyle({ left: '200px', top: '56px' })
  })

  it('has no accessibility violations with a split report and its menu', async () => {
    setup(definition([inBand], band({ break: true })))
    const { container } = await renderApp(`/documents/${id}`)
    const section = await screen.findByTestId('section-s1')
    await within(section).findAllByRole('columnheader', { name: /revenue/i })
    expect(await axeViolations(container)).toEqual([])
    await openSplit(userEvent.setup())
    expect(await axeViolations(screen.getByRole('menu'))).toEqual([])
  })
})
