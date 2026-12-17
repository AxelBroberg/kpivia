// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000f7'

const sales = {
  queryId: 'q1',
  columns: [
    { name: 'region', type: 'string', label: 'Region', semantic: { role: 'dimension' } },
    { name: 'revenue', type: 'integer', label: 'Revenue', semantic: { role: 'measure' } },
  ],
  data: [
    ['North', 'South', 'East'],
    [1500, 60, 30],
  ],
  rowCount: 3,
  truncated: false,
}

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Sales',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const block = (over: Record<string, unknown>) => ({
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
  ...over,
})

const definition = (b: unknown) => ({
  schemaVersion: 1,
  queries: [
    {
      id: 'q1',
      name: 'Sales',
      query: {
        kind: 'semantic',
        measures: ['orders.revenue'],
        dimensions: [{ field: 'orders.region' }],
      },
    },
  ],
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [b] }],
})

function setup(def: unknown, permissions = ['content.read', 'content.create', 'query.builder']) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({ permissions: permissions.map((key) => ({ key, description: key })) }),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(sales),
    'GET /api/v1/semantic/models': () => jsonResponse([]),
  })
}

const column = (el: HTMLElement, index: number) =>
  [...el.querySelectorAll('tbody tr')].map(
    (r) => within(r as HTMLElement).getAllByRole('cell')[index]?.textContent ?? '',
  )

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

afterEach(() => {
  vi.restoreAllMocks()
})

describe('the Format section of the right panel', () => {
  it('formats a table column through the shared panel, hides one, and undoes it', async () => {
    const user = userEvent.setup()
    setup(definition(block({})))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await within(el).findByRole('columnheader', { name: 'Region' })
    expect(column(el, 1)).toEqual(['1,500', '60', '30'])
    await user.click(el)
    const picker = await screen.findByLabelText('Column to format')
    fireEvent.change(picker, { target: { value: 'revenue' } })
    fireEvent.change(await screen.findByLabelText('Preset'), { target: { value: 'sek0' } })
    await waitFor(() => {
      expect(column(el, 1)[0]).toContain('SEK')
    })
    // Alignment of the column and a threshold rule colour the cells.
    fireEvent.change(screen.getByLabelText('Alignment'), { target: { value: 'center' } })
    await waitFor(() => {
      expect(el.querySelector('tbody td.text-center')).not.toBeNull()
    })
    await user.click(screen.getByRole('button', { name: 'Add rule' }))
    await waitFor(() => {
      expect(el.querySelector('tbody td[style*="background"]')).not.toBeNull()
    })
    await user.click(screen.getByRole('checkbox', { name: 'Totals row' }))
    await waitFor(() => {
      expect(el.querySelectorAll('tfoot td')).toHaveLength(2)
    })
    expect(await axeViolations()).toEqual([])
    await user.click(screen.getByRole('checkbox', { name: 'Hide column' }))
    await waitFor(() => {
      expect(within(el).queryByRole('columnheader', { name: 'Revenue' })).toBeNull()
    })
    // Reset is a step of its own; undo brings the edit burst back as one step.
    await user.click(screen.getByRole('button', { name: 'Reset formatting' }))
    await waitFor(() => {
      expect(column(el, 1)).toEqual(['1,500', '60', '30'])
    })
    await user.click(screen.getByRole('button', { name: 'Undo' }))
    await waitFor(() => {
      expect(el.querySelectorAll('tfoot td').length).toBe(1)
    })
    await user.click(screen.getByRole('button', { name: 'Undo' }))
    await waitFor(() => {
      expect(column(el, 1)).toEqual(['1,500', '60', '30'])
    })
  })

  it('switches the chart type within compatible kinds and styles the chart', async () => {
    const user = userEvent.setup()
    setup(
      definition(
        block({
          type: 'chart',
          kind: 'column',
          assignment: { category: ['region'], values: ['revenue'] },
        }),
      ),
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await user.click(el)
    const type = await screen.findByLabelText('Chart type')
    expect(within(type).getByRole('option', { name: 'Pie chart' })).toBeInTheDocument()
    fireEvent.change(type, { target: { value: 'bar' } })
    await waitFor(() => {
      expect(screen.getByLabelText<HTMLSelectElement>('Chart type').value).toBe('bar')
    })
    expect(screen.getByLabelText('Stacking')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Value axis title'), { target: { value: 'Sales' } })
    await waitFor(() => {
      expect(screen.getByLabelText<HTMLInputElement>('Value axis title').value).toBe('Sales')
    })
    expect(screen.getByLabelText('Colour of Revenue')).toBeInTheDocument()
    expect(await axeViolations()).toEqual([])
  })

  it('formats a number cell and shows the saved format in Reading mode', async () => {
    const user = userEvent.setup()
    const cell = block({
      type: 'cell',
      kind: 'number',
      assignment: { values: ['revenue'] },
      format: {
        format: { revenue: { style: 'currency', currency: 'EUR', decimals: 0 } },
        conditional: [
          { kind: 'threshold', column: 'revenue', operator: '>', value: 100, status: 'good' },
        ],
        columnStyle: { revenue: { align: 'right' } },
      },
    })
    setup(definition(cell))
    await renderApp(`/documents/${id}`)
    const value = await screen.findByTestId('number-value')
    await waitFor(() => {
      expect(value.textContent).toContain('1,590')
    })
    expect(value.textContent).toContain('€')
    // The status is text as well as colour.
    expect(value.textContent).toContain('good')
    await user.click(screen.getByTestId('block-b1'))
    expect(await screen.findByLabelText('Alignment of the number')).toHaveValue('right')
    expect(await axeViolations()).toEqual([])
  })

  it('colours the measure cells of a cross table by rules, with the status as text', async () => {
    const user = userEvent.setup()
    setup(
      definition(
        block({
          kind: 'cross',
          assignment: { rows: ['region'], values: ['revenue'] },
          format: {
            conditional: [
              { kind: 'threshold', column: 'revenue', operator: '>', value: 100, status: 'good' },
            ],
          },
        }),
      ),
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await waitFor(() => {
      expect(el.querySelectorAll('tbody td[style*="background"]')).toHaveLength(1)
    })
    const cell = el.querySelector('tbody td[style*="background"]')
    expect(cell?.textContent).toContain('good')
    expect(cell?.textContent).toContain('1,500')
    await user.click(el)
    // The panel edits the same rules; no whole-row option on a cross table.
    expect(await screen.findByText('Conditional formatting')).toBeInTheDocument()
    expect(screen.queryByRole('checkbox', { name: 'Colour the whole row' })).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Add rule' }))
    await waitFor(() => {
      expect(screen.getAllByLabelText('Type').length).toBe(2)
    })
    expect(await axeViolations()).toEqual([])
  })

  it('shows the format to a reader without edit rights', async () => {
    setup(
      definition(
        block({
          format: {
            format: { revenue: { decimals: 1 } },
            striped: false,
            columnStyle: { region: { hidden: true } },
          },
        }),
      ),
      ['content.read'],
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await within(el).findByRole('columnheader', { name: 'Revenue' })
    expect(within(el).queryByRole('columnheader', { name: 'Region' })).toBeNull()
    expect(column(el, 0)).toEqual(['1,500.0', '60.0', '30.0'])
    expect(el.querySelector('tbody tr.odd\\:bg-muted\\/30')).toBeNull()
  })

  it('applies cross table rules: totals, lines and zone formatting', async () => {
    const user = userEvent.setup()
    setup(
      definition(
        block({
          kind: 'cross',
          assignment: { rows: ['region'], columns: [], values: ['revenue'] },
        }),
      ),
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await within(el).findByTestId('cross-table')
    expect(el.querySelector('tfoot')).toBeNull()
    await user.click(el)
    fireEvent.change(await screen.findByLabelText('Totals'), { target: { value: 'column' } })
    await waitFor(() => {
      expect(el.querySelector('tfoot')).not.toBeNull()
    })
    fireEvent.change(screen.getByLabelText('Lines between cells'), { target: { value: 'grid' } })
    await waitFor(() => {
      expect(el.querySelector('tbody td.border-b')).not.toBeNull()
    })
    fireEvent.change(screen.getByLabelText('Format'), { target: { value: 'header' } })
    await user.click(screen.getByRole('checkbox', { name: 'Italic' }))
    await waitFor(() => {
      expect(el.querySelector('thead th.italic')).not.toBeNull()
    })
    expect(await axeViolations()).toEqual([])
    await user.click(screen.getByRole('button', { name: 'Reset cross table rules' }))
    await waitFor(() => {
      expect(el.querySelector('tfoot')).toBeNull()
    })
  })

  it('adds threshold rules to a chart: only the measure, no whole-row or scales', async () => {
    const user = userEvent.setup()
    setup(
      definition(
        block({
          type: 'chart',
          kind: 'column',
          assignment: { category: ['region'], values: ['revenue'] },
        }),
      ),
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await user.click(el)
    expect(await screen.findByText(/colours the bars, markers or slices/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Add rule' }))
    expect(await screen.findByLabelText('Condition')).toBeInTheDocument()
    expect(screen.getByLabelText('Colour')).toBeInTheDocument()
    expect(screen.queryByLabelText('Type')).toBeNull()
    expect(screen.queryByRole('checkbox', { name: /whole row/i })).toBeNull()
    expect(screen.getByRole('button', { name: 'Remove rule' })).toBeInTheDocument()
    expect(await axeViolations()).toEqual([])
    await user.click(screen.getByRole('button', { name: 'Remove rule' }))
    expect(await screen.findByText(/colours the bars, markers or slices/)).toBeInTheDocument()
  })

  it('is in Swedish', async () => {
    await changeLanguage('sv')
    const user = userEvent.setup()
    setup(definition(block({})))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await user.click(el)
    expect(await screen.findByLabelText('Kolumn att formatera')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Lägg till regel' })).toBeInTheDocument()
  })
})
