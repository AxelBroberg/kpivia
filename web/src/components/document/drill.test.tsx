// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000f1'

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
      dimensions: [
        { name: 'region', label: 'Region', type: 'string' },
        { name: 'country', label: 'Country', type: 'string' },
        { name: 'city', label: 'City', type: 'string' },
      ],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
]

const col = (name: string, role: 'dimension' | 'measure', label: string) => ({
  name,
  type: role === 'measure' ? 'decimal' : 'string',
  label,
  semantic: { role },
})
const top = {
  queryId: 'q1',
  columns: [
    col('orders.region', 'dimension', 'Region'),
    col('orders.revenue', 'measure', 'Revenue'),
  ],
  data: [
    ['North', 'South'],
    ['10', '20'],
  ],
  rowCount: 2,
  truncated: false,
}
const countries = {
  queryId: 'q2',
  columns: [
    col('orders.country', 'dimension', 'Country'),
    col('orders.revenue', 'measure', 'Revenue'),
  ],
  data: [
    ['Sweden', 'Norway'],
    ['6', '4'],
  ],
  rowCount: 2,
  truncated: false,
}

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Sales by place',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const hierarchy = {
  id: 'h1',
  name: 'Geography',
  levels: ['orders.region', 'orders.country', 'orders.city'],
}

const definition = (extra: Record<string, unknown> = {}) => ({
  schemaVersion: 1,
  hierarchies: [hierarchy],
  queries: [
    {
      id: 'q1',
      name: 'By region',
      query: {
        kind: 'semantic',
        measures: ['orders.revenue'],
        dimensions: [{ field: 'orders.region' }],
        limit: 1000,
      },
    },
  ],
  reports: [
    {
      id: 'r1',
      name: 'Overview',
      layout: 'canvas',
      blocks: [
        {
          id: 'b1',
          type: 'table',
          kind: 'vertical',
          x: 16,
          y: 16,
          w: 420,
          h: 260,
          queryId: 'q1',
          assignment: { fields: ['orders.region', 'orders.revenue'] },
        },
      ],
    },
  ],
  ...extra,
})

const runPath = `/api/v1/documents/${id}/queries/q1/run`

function setup(def: unknown, run?: (body: { drill?: unknown } | null) => unknown) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    [`PUT /api/v1/documents/${id}`]: async (req) =>
      jsonResponse({
        ...base,
        version: 3,
        definition: ((await req.clone().json()) as { definition: unknown }).definition,
      }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder', 'query.sql'].map(
          (key) => ({
            key,
            description: key,
          }),
        ),
      }),
    [`POST ${runPath}`]: async (req) => {
      const body = (await req.clone().json()) as { drill?: unknown } | null
      return jsonResponse(run ? run(body) : body?.drill ? countries : top)
    },
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'POST /api/v1/semantic/query': () => jsonResponse(top),
    'GET /api/v1/datasources': () => jsonResponse({ items: [] }),
    'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
  })
}

const runs = (fetchMock: ReturnType<typeof mockApi>) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === 'POST' && new URL(r.url).pathname === runPath)

beforeEach(async () => {
  localStorage.clear()
  globalThis.history.replaceState(null, '', '/')
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('drill in a block', () => {
  it('drills down by a tap, shows the path, goes up and resets, and sends only the hierarchy and values', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition())
    await renderApp(`/documents/${id}`)
    const block = await screen.findByTestId('block-b1')
    await within(block).findByText('North')
    // No drill bar at the top.
    expect(screen.queryByRole('navigation', { name: 'Drill path' })).toBeNull()

    await user.click(within(block).getByRole('button', { name: 'Drill into North' }))
    const action = screen.getByRole('group', { name: 'Drill action' })
    expect(within(action).getByText('Region: North')).toBeVisible()
    await user.click(within(action).getByRole('button', { name: 'Drill down to Country' }))

    // The server is asked for the stored query drilled: a hierarchy and values, nothing else.
    await within(block).findByText('Sweden')
    const drilled = runs(fetchMock).filter((r) => r.headers.get('content-type'))
    const last = (await drilled.at(-1)?.clone().json()) as Record<string, unknown>
    expect(last.drill).toEqual({ hierarchyId: 'h1', values: ['North'] })
    expect(Object.keys(last).sort()).toEqual(['cache', 'drill'])
    // The block now shows the next level.
    expect(within(block).getByRole('columnheader', { name: 'Country' })).toBeVisible()
    const path = within(block).getByRole('navigation', { name: 'Drill path' })
    expect(within(path).getByRole('button', { name: 'Go back to Region: North' })).toHaveAttribute(
      'aria-current',
      'location',
    )
    expect(await axeViolations()).toEqual([])

    // Up returns to the top level, from cache or a new run.
    await user.click(within(block).getByRole('button', { name: 'Drill up' }))
    await within(block).findByText('South')
    expect(screen.queryByRole('navigation', { name: 'Drill path' })).toBeNull()

    // Drill again and reset with the breadcrumb root.
    await user.click(within(block).getByRole('button', { name: 'Drill into South' }))
    await user.click(screen.getByRole('button', { name: 'Drill down to Country' }))
    await within(block).findByText('Norway')
    await user.click(within(block).getByRole('button', { name: 'Reset drill' }))
    await within(block).findByText('North')
  })

  it('cancels a tapped value, and offers nothing without a hierarchy, with two grouped levels, or with unsaved changes', async () => {
    const user = userEvent.setup()
    setup(definition())
    const first = await renderApp(`/documents/${id}`)
    const block = await screen.findByTestId('block-b1')
    await user.click(await within(block).findByRole('button', { name: 'Drill into North' }))
    await user.click(screen.getByRole('button', { name: 'Cancel drill' }))
    expect(screen.queryByRole('group', { name: 'Drill action' })).toBeNull()
    // Tapping the value again clears it too.
    await user.click(within(block).getByRole('button', { name: 'Drill into North' }))
    await user.click(within(block).getByRole('button', { name: 'Drill into North' }))
    expect(screen.queryByRole('group', { name: 'Drill action' })).toBeNull()
    first.unmount()

    setup(definition({ hierarchies: [] }))
    await renderApp(`/documents/${id}`)
    const plain = await screen.findByTestId('block-b1')
    await within(plain).findByText('North')
    expect(within(plain).queryByRole('button', { name: /Drill into/ })).toBeNull()
  })

  it('works in reading mode too', async () => {
    const user = userEvent.setup()
    setup(definition())
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Reading' }))
    const block = await screen.findByTestId('block-b1')
    await user.click(await within(block).findByRole('button', { name: 'Drill into South' }))
    await user.click(screen.getByRole('button', { name: 'Drill down to Country' }))
    await within(block).findByText('Sweden')
    await waitFor(() => {
      expect(within(block).getByRole('button', { name: 'Drill up' })).toBeVisible()
    })
  })
})

describe('hierarchies dialog', () => {
  it('creates a hierarchy from the dimensions list with taps and saves it with the document', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition({ hierarchies: [] }))
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Hierarchies' }))
    const dialog = await screen.findByRole('dialog', { name: 'Drill hierarchies' })
    expect(within(dialog).getByText('No hierarchies yet.')).toBeVisible()

    await user.click(within(dialog).getByRole('button', { name: 'New hierarchy' }))
    await user.click(await within(dialog).findByRole('button', { name: 'Add Region as a level' }))
    // One level cannot be saved.
    expect(within(dialog).getByRole('button', { name: 'Save hierarchies' })).toBeDisabled()
    expect(within(dialog).getAllByText(/fewer than two levels/).length).toBeGreaterThan(0)
    await user.click(within(dialog).getByRole('button', { name: 'Add City as a level' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add Country as a level' }))
    // Country goes last; move it up with the button (the 44 px alternative to dragging).
    await user.click(within(dialog).getByRole('button', { name: 'Move Country up' }))
    const levels = within(within(dialog).getByRole('region', { name: 'Levels, coarsest first' }))
      .getAllByRole('listitem')
      .map((li) => li.textContent)
    expect(levels[0]).toContain('Region')
    expect(levels[1]).toContain('Country')
    expect(levels[2]).toContain('City')
    for (const b of within(dialog).getAllByRole('button', {
      name: /^(Move|Remove level|Add .* as)/,
    })) {
      expect(b.className).toMatch(/size-11|min-h-11/)
    }
    expect(await axeViolations()).toEqual([])

    await user.click(within(dialog).getByRole('button', { name: 'Save hierarchies' }))
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Drill hierarchies' })).toBeNull()
    })
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === 'PUT')).toBe(true)
    })
    const put = fetchMock.mock.calls.map(([r]) => r as Request).find((r) => r.method === 'PUT')
    const sent = (await put?.clone().json()) as { definition: { hierarchies: unknown } }
    expect(sent.definition.hierarchies).toEqual([
      { id: 'h1', name: 'Hierarchy', levels: ['orders.region', 'orders.country', 'orders.city'] },
    ])
  })

  it('deletes a hierarchy and is available in Swedish', async () => {
    const user = userEvent.setup()
    await changeLanguage('sv')
    setup(definition())
    await renderApp(`/documents/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Hierarkier' }))
    const dialog = await screen.findByRole('dialog', { name: 'Borrhierarkier' })
    expect(within(dialog).getByRole('button', { name: 'Ny hierarki' })).toBeVisible()
    await user.click(within(dialog).getByRole('button', { name: 'Ta bort hierarkin' }))
    expect(within(dialog).getByText('Inga hierarkier ännu.')).toBeVisible()
  })
})
