// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000e1'

const models = [
  {
    id: '01940000-0000-7000-8000-000000000031',
    version: 1,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    model: {
      name: 'orders',
      label: 'Orders',
      data_source: 'dw',
      dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
]

const sales = {
  queryId: 'q1',
  columns: [
    { name: 'orders.region', type: 'string', label: 'Region', semantic: { role: 'dimension' } },
    { name: 'orders.revenue', type: 'decimal', label: 'Revenue', semantic: { role: 'measure' } },
  ],
  data: [
    ['North', 'South', 'East'],
    ['10', '20', '30'],
  ],
  rowCount: 3,
  truncated: false,
}
const budget = {
  queryId: 'q2',
  columns: [
    { name: 'plan.region', type: 'string', label: 'Region', semantic: { role: 'dimension' } },
    { name: 'plan.budget', type: 'decimal', label: 'Budget', semantic: { role: 'measure' } },
  ],
  data: [
    ['south', 'West', 'North'],
    ['25', '40', '12'],
  ],
  rowCount: 3,
  truncated: false,
}

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Plan vs actual',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const queries = [
  {
    id: 'q1',
    name: 'Sales',
    query: {
      kind: 'semantic',
      measures: ['orders.revenue'],
      dimensions: [{ field: 'orders.region' }],
    },
  },
  {
    id: 'q2',
    name: 'Budget',
    query: { kind: 'semantic', measures: ['plan.budget'], dimensions: [{ field: 'plan.region' }] },
  },
]

const mergeKeys = [
  {
    name: 'Region',
    fields: [
      { queryId: 'q1', field: 'orders.region' },
      { queryId: 'q2', field: 'plan.region' },
    ],
  },
]

const block = (assignment: unknown, extra: object = {}) => ({
  id: 'b1',
  type: 'table',
  kind: 'vertical',
  queryId: 'q1',
  x: 16,
  y: 16,
  w: 420,
  h: 220,
  z: 0,
  assignment,
  ...extra,
})

const definition = (blocks: unknown[], keys?: unknown[], sections?: unknown[]) => ({
  schemaVersion: 1,
  queries,
  ...(keys ? { mergeKeys: keys } : {}),
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', sections, blocks }],
})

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
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(sales),
    [`POST /api/v1/documents/${id}/queries/q2/run`]: () => jsonResponse(budget),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
  })
}

function must<T>(v: T | null | undefined): T {
  if (v === null || v === undefined) throw new Error('expected a value')
  return v
}

const cells = (el: HTMLElement, column: number) =>
  within(el)
    .getAllByRole('row')
    .slice(1)
    .map((r) => within(r).getAllByRole('cell')[column]?.textContent ?? '')

beforeEach(async () => {
  localStorage.clear()
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

afterEach(() => {
  toast.dismiss()
  vi.restoreAllMocks()
})

describe('merged dimensions in the document editor', () => {
  it('shows a block that combines a merged dimension with measures of two queries as joined rows', async () => {
    setup(
      definition(
        [block({ fields: ['m:Region', 'orders.revenue', 'q:q2:plan.budget'] })],
        mergeKeys,
      ),
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await within(el).findByRole('columnheader', { name: 'Region' })
    await waitFor(() => {
      expect(cells(el, 0)).toEqual(['North', 'South', 'East', 'West'])
    })
    expect(cells(el, 1)).toEqual(['10', '20', '30', '–'])
    expect(cells(el, 2)).toEqual(['12', '25', '–', '40'])
    expect(within(el).getByRole('columnheader', { name: 'Budget' })).toBeVisible()
  })

  it('a block with objects of one query is unchanged', async () => {
    setup(definition([block({ fields: ['orders.region', 'orders.revenue'] })], mergeKeys))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await waitFor(() => {
      expect(cells(el, 0)).toEqual(['North', 'South', 'East'])
    })
  })

  it('lists merged dimensions at the top of the data panel and as a slot chip with its source queries', async () => {
    const user = userEvent.setup()
    setup(definition([block({ fields: ['m:Region', 'orders.revenue'] })], mergeKeys))
    await renderApp(`/documents/${id}`)
    const panel = await screen.findByTestId('merged-dimensions')
    expect(within(panel).getByRole('button', { name: 'Add merged dimension Region' })).toBeVisible()
    const el = await screen.findByTestId('block-b1')
    await user.click(el)
    const slot = await screen.findByTestId('slot-fields')
    const show = within(slot).getByRole('button', { name: 'Show the queries Region joins' })
    expect(show).toHaveAttribute('aria-expanded', 'false')
    await user.click(show)
    const sources = within(slot).getByRole('list', { name: 'Queries joined by Region' })
    expect(sources).toHaveTextContent('Sales: orders.region')
    expect(sources).toHaveTextContent('Budget: plan.region')
    expect(await axeViolations(slot)).toEqual([])
    expect(await axeViolations(panel)).toEqual([])
  })

  it('refuses an object of a second query with a clear message and a one-tap merge action', async () => {
    const user = userEvent.setup()
    setup(definition([block({ fields: ['orders.region', 'orders.revenue'] })]))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await user.click(el)
    await user.selectOptions(await screen.findByRole('combobox', { name: 'Queries' }), 'q2')
    await user.click(await screen.findByRole('tab', { name: 'Measures' }))
    await user.click(await screen.findByRole('button', { name: 'Add Budget' }))
    const message = await screen.findByText('Merge a dimension with Budget first')
    expect(message).toBeVisible()
    const notice = must(message.closest('[data-sonner-toast]'))
    const action = within(notice as HTMLElement).getByRole('button', { name: 'Merge dimensions…' })
    expect(action.className).toMatch(/min-h-11/)
    await user.click(action)
    expect(await screen.findByRole('dialog', { name: 'Merge dimensions' })).toBeVisible()
  })

  it('creates a merged dimension from a suggestion and from a manual pick, then axe is clean', async () => {
    const user = userEvent.setup()
    setup(definition([block({ fields: ['orders.region', 'orders.revenue'] })]))
    await renderApp(`/documents/${id}`)
    await screen.findByTestId('block-b1')
    await user.click(await screen.findByRole('button', { name: 'Merge dimensions…' }))
    const dialog = await screen.findByRole('dialog', { name: 'Merge dimensions' })
    // Both queries have a Region dimension: one tap merges them.
    const suggestion = await within(dialog).findByRole('button', {
      name: /Merge Region \(Sales, Budget\)/,
    })
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(suggestion)
    const sourcesButton = await within(dialog).findByRole('button', {
      name: 'Show the queries Region joins',
    })
    await user.click(sourcesButton)
    expect(
      within(dialog).getByRole('list', { name: 'Queries joined by Region' }),
    ).toHaveTextContent('Budget: plan.region')

    // Manual: pick one dimension per query and name it.
    await user.selectOptions(within(dialog).getByLabelText('Dimension in Sales'), 'orders.region')
    await user.selectOptions(within(dialog).getByLabelText('Dimension in Budget'), 'plan.region')
    await user.type(within(dialog).getByLabelText('Name of the merged dimension'), 'Area')
    await user.click(within(dialog).getByRole('button', { name: 'Create merged dimension' }))
    expect(await within(dialog).findByLabelText('Name of Area')).toBeVisible()
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    const panel = await screen.findByTestId('merged-dimensions')
    expect(within(panel).getByRole('button', { name: 'Add merged dimension Region' })).toBeVisible()
    expect(within(panel).getByRole('button', { name: 'Add merged dimension Area' })).toBeVisible()
  })

  it('repeats a section over a merged dimension and filters every query by it', async () => {
    setup(
      definition(
        [
          block(
            { fields: ['m:Region', 'orders.revenue', 'q:q2:plan.budget'] },
            { sectionId: 's1', x: 8, y: 8 },
          ),
        ],
        mergeKeys,
        [{ id: 's1', dimension: 'm:Region' }],
      ),
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await within(el).findByRole('columnheader', { name: 'Region' })
    // The first value of the merged dimension (North) filters both queries.
    await waitFor(() => {
      expect(cells(el, 0)).toEqual(['North'])
    })
    expect(cells(el, 1)).toEqual(['10'])
    expect(cells(el, 2)).toEqual(['12'])
  })
})
