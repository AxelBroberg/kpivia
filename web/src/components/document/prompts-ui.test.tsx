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

const asked = (filters: unknown[]) => ({
  id: 'q1',
  name: 'Revenue by status',
  query: {
    kind: 'semantic',
    measures: ['orders.revenue'],
    dimensions: [{ field: 'orders.status' }],
    limit: 1000,
    filters,
  },
})

function definition(prompts: unknown[], filters: unknown[]) {
  return {
    schemaVersion: 1,
    prompts,
    queries: [asked(filters)],
    reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [block] }],
  }
}

const required = { id: 'p1', label: 'Status', type: 'text' }
const optional = { id: 'p2', label: 'Minimum', type: 'number', optional: true }
const filters = [
  { field: 'orders.status', op: 'eq', prompt: 'p1' },
  { field: 'orders.revenue', op: 'gte', prompt: 'p2' },
]

function setup(def: unknown) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    [`PUT /api/v1/documents/${id}`]: () => jsonResponse({ ...base, version: 3, definition: def }),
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
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('document prompts', () => {
  it('asks when the document opens, blocks the run until a required prompt is answered, then runs with the values', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([required, optional], filters))
    await renderApp(`/documents/${id}`)

    const dialog = await screen.findByRole('dialog', { name: 'Prompts' })
    // Nothing runs, and the block says why.
    expect(calls(fetchMock, 'POST', runPath)).toHaveLength(0)
    expect(screen.getByTestId('block-b1')).toHaveTextContent('Answer the prompts')
    const run = within(dialog).getByRole('button', { name: 'Run' })
    expect(run).toBeDisabled()
    expect(within(dialog).getByText('1 required prompt needs an answer.')).toBeVisible()
    // The optional prompt starts skipped.
    expect(within(dialog).getByRole('button', { name: 'Skip Minimum' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(await axeViolations()).toEqual([])

    await user.type(within(dialog).getByRole('textbox', { name: 'Status' }), 'paid')
    expect(run).toBeEnabled()
    await user.click(run)

    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    // Only the prompt that was answered is sent: the skipped one drops its filter.
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({
      cache: 'use',
      prompts: [{ id: 'p1', values: ['paid'] }],
    })
    expect(screen.queryByRole('dialog', { name: 'Prompts' })).not.toBeInTheDocument()
    expect(
      await within(screen.getByTestId('block-b1')).findByRole('columnheader', { name: /status/i }),
    ).toBeVisible()
    // The values are in the address, never in the document.
    expect(globalThis.location.search).toBe('?p.p1=paid')
  })

  it('answers an optional prompt with a typed number', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([required, optional], filters))
    await renderApp(`/documents/${id}`)
    const dialog = await screen.findByRole('dialog', { name: 'Prompts' })
    await user.type(within(dialog).getByRole('textbox', { name: 'Status' }), 'paid')
    await user.click(within(dialog).getByRole('button', { name: 'Skip Minimum' }))
    await user.type(within(dialog).getByRole('spinbutton', { name: 'Minimum' }), '10.5')
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({
      cache: 'use',
      prompts: [
        { id: 'p1', values: ['paid'] },
        { id: 'p2', values: [10.5] },
      ],
    })
  })

  it('takes several values with chips for a multi prompt and a switch for true or false', async () => {
    const user = userEvent.setup()
    const prompts = [
      { id: 'p1', label: 'Statuses', type: 'text', multi: true },
      { id: 'p2', label: 'Paid only', type: 'boolean' },
    ]
    const fetchMock = setup(
      definition(prompts, [
        { field: 'orders.status', op: 'in', prompt: 'p1' },
        { field: 'orders.status', op: 'eq', prompt: 'p2' },
      ]),
    )
    await renderApp(`/documents/${id}`)
    const dialog = await screen.findByRole('dialog', { name: 'Prompts' })
    const input = within(dialog).getByRole('textbox', { name: 'Statuses' })
    await user.type(input, 'paid{Enter}')
    await user.type(input, 'open')
    await user.click(within(dialog).getByRole('button', { name: 'Add' }))
    expect(within(dialog).getByRole('button', { name: 'Remove paid' })).toBeVisible()
    await user.click(within(dialog).getByRole('button', { name: 'Remove open' }))
    await user.type(input, 'refunded{Enter}')
    const sw = within(dialog).getByRole('switch', { name: 'Paid only' })
    expect(sw).toHaveAttribute('aria-checked', 'false')
    await user.click(sw)
    expect(sw).toHaveAttribute('aria-checked', 'true')
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({
      cache: 'use',
      prompts: [
        { id: 'p1', values: ['paid', 'refunded'] },
        { id: 'p2', values: [true] },
      ],
    })
  })

  it('offers a searchable list of static values', async () => {
    const user = userEvent.setup()
    const prompts = [
      {
        id: 'p1',
        label: 'Status',
        type: 'text',
        values: {
          kind: 'static',
          items: [{ value: 'paid', label: 'Paid in full' }, { value: 'open' }, { value: 'void' }],
        },
      },
    ]
    const fetchMock = setup(
      definition(prompts, [{ field: 'orders.status', op: 'eq', prompt: 'p1' }]),
    )
    await renderApp(`/documents/${id}`)
    const dialog = await screen.findByRole('dialog', { name: 'Prompts' })
    expect(within(dialog).getAllByRole('radio')).toHaveLength(3)
    await user.type(within(dialog).getByRole('searchbox', { name: 'Search Status' }), 'pa')
    expect(within(dialog).getAllByRole('radio')).toHaveLength(1)
    await user.click(within(dialog).getByRole('radio', { name: 'Paid in full' }))
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({
      cache: 'use',
      prompts: [{ id: 'p1', values: ['paid'] }],
    })
  })

  it('asks again on Refresh with the last values filled in', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition([required], [filters[0]]))
    await renderApp(`/documents/${id}`)
    let dialog = await screen.findByRole('dialog', { name: 'Prompts' })
    await user.type(within(dialog).getByRole('textbox', { name: 'Status' }), 'paid')
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })

    await user.click(screen.getByRole('button', { name: 'Refresh document' }))
    dialog = await screen.findByRole('dialog', { name: 'Prompts' })
    const field = within(dialog).getByRole('textbox', { name: 'Status' })
    expect(field).toHaveValue('paid')
    await user.clear(field)
    await user.type(field, 'open')
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(2)
    })
    expect(await body(calls(fetchMock, 'POST', runPath)[1])).toEqual({
      cache: 'use',
      prompts: [{ id: 'p1', values: ['open'] }],
    })
  })

  it('runs without asking when a link answers every required prompt', async () => {
    globalThis.history.replaceState(null, '', '/?p.p1=paid')
    const fetchMock = setup(definition([required], [filters[0]]))
    await renderApp(`/documents/${id}?p.p1=paid`)
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    expect(screen.queryByRole('dialog', { name: 'Prompts' })).not.toBeInTheDocument()
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({
      cache: 'use',
      prompts: [{ id: 'p1', values: ['paid'] }],
    })
  })

  it('does not ask a document without prompts', async () => {
    const fetchMock = setup({
      schemaVersion: 1,
      queries: [asked([])],
      reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [block] }],
    })
    await renderApp(`/documents/${id}`)
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', runPath)).toHaveLength(1)
    })
    expect(screen.queryByRole('dialog', { name: 'Prompts' })).not.toBeInTheDocument()
    expect(await body(calls(fetchMock, 'POST', runPath)[0])).toEqual({ cache: 'use' })
  })

  it('lets an author bind a query filter to a prompt that is made on the fly, and save it', async () => {
    const user = userEvent.setup()
    const fetchMock = setup({
      schemaVersion: 1,
      queries: [asked([])],
      reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [block] }],
    })
    await renderApp(`/documents/${id}`)
    const [edit] = await screen.findAllByRole('button', { name: 'Edit queries…' })
    if (!edit) throw new Error('no Edit queries button')
    await user.click(edit)
    const dialog = await screen.findByRole('dialog', { name: 'Queries' })
    await user.click(await within(dialog).findByRole('button', { name: 'Add Status as filter' }))
    const list = within(dialog).getByRole('list', { name: 'Query filters' })
    const source = within(list).getByRole('combobox', { name: 'Value of Status' })
    await user.selectOptions(source, 'prompt')
    // A prompt named after the field now exists and is the one the filter asks.
    const chosen = within(list).getByRole('combobox', { name: 'Prompt for Status' })
    expect(chosen).toHaveDisplayValue('Status')
    expect(
      within(list).queryByRole('textbox', { name: /value for status/i }),
    ).not.toBeInTheDocument()
    expect(await axeViolations()).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))

    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(1)
    })
    const saved = (await body(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)[0])) as {
      definition: {
        prompts: { id: string; label: string; type: string }[]
        queries: { query: { filters: unknown[] } }[]
      }
    }
    expect(saved.definition.prompts).toEqual([{ id: 'p1', label: 'Status', type: 'text' }])
    expect(saved.definition.queries[0]?.query.filters).toEqual([
      { field: 'orders.status', op: 'eq', prompt: 'p1' },
    ])
  })

  it('lets an author add, edit and delete prompts in design mode', async () => {
    const user = userEvent.setup()
    setup(definition([required], [filters[0]]))
    globalThis.history.replaceState(null, '', '/?p.p1=paid')
    await renderApp(`/documents/${id}?p.p1=paid`)
    await user.click(await screen.findByRole('button', { name: 'Prompts' }))
    const dialog = await screen.findByRole('dialog', { name: 'Prompts' })
    expect(within(dialog).getByText('Used by 1 filter')).toBeVisible()
    await user.click(within(dialog).getByRole('button', { name: 'Add prompt' }))
    const label = within(dialog).getByRole('textbox', { name: 'Question' })
    await user.clear(label)
    await user.type(label, 'Year')
    await user.tab()
    await user.selectOptions(within(dialog).getByRole('combobox', { name: 'Type' }), 'number')
    await user.click(within(dialog).getByRole('checkbox', { name: 'Optional (can be skipped)' }))
    expect(within(dialog).getByRole('button', { name: 'Year' })).toHaveAttribute(
      'aria-current',
      'true',
    )
    expect(await axeViolations()).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Delete Year' }))
    expect(within(dialog).queryByRole('button', { name: 'Year' })).not.toBeInTheDocument()
    // Deleting a prompt that a filter asks removes that filter too.
    await user.click(within(dialog).getByRole('button', { name: 'Status' }))
    await user.click(within(dialog).getByRole('button', { name: 'Delete Status' }))
    expect(within(dialog).getByText('No prompts yet')).toBeVisible()
  })

  it('speaks Swedish', async () => {
    await changeLanguage('sv')
    setup(definition([required], [filters[0]]))
    await renderApp(`/documents/${id}`)
    const dialog = await screen.findByRole('dialog', { name: 'Frågor' })
    expect(within(dialog).getByRole('button', { name: 'Kör' })).toBeDisabled()
    expect(within(dialog).getByText('1 obligatorisk fråga saknar svar.')).toBeVisible()
  })

  describe('cascading', () => {
    const country = {
      id: 'p1',
      label: 'Status',
      type: 'text',
      values: { kind: 'field', model: 'orders', field: 'status' },
    }
    const city = {
      id: 'p2',
      label: 'Region',
      type: 'text',
      dependsOn: 'p1',
      values: { kind: 'field', model: 'orders', field: 'region' },
    }
    const column = (name: string, values: string[]) => ({
      ...result,
      columns: [{ name, type: 'string' }],
      data: [values],
      rowCount: values.length,
    })

    it('narrows the child list by the parent answer with a typed filter, and clears a stale answer', async () => {
      const user = userEvent.setup()
      const fetchMock = setup(definition([country, city], []))
      const semantic: unknown[] = []
      fetchMock.mockImplementation(async (input, init) => {
        const r = input instanceof Request ? input : new Request(String(input), init)
        const path = new URL(r.url).pathname
        if (path === '/api/v1/semantic/query') {
          const b = (await r.clone().json()) as {
            query: { dimensions: { field: string }[]; filters?: { values: string[] }[] }
          }
          semantic.push(b.query)
          if (b.query.dimensions[0]?.field === 'orders.status')
            return jsonResponse(column('status', ['paid', 'open']))
          const f = b.query.filters?.[0]?.values[0]
          return jsonResponse(
            column('region', f === 'paid' ? ['north', 'south'] : f === 'open' ? ['east'] : ['all']),
          )
        }
        if (path === `/api/v1/documents/${id}`)
          return jsonResponse({ ...base, definition: definition([country, city], []) })
        if (path === '/api/v1/permissions/mine')
          return jsonResponse({
            permissions: ['content.read', 'query.builder'].map((key) => ({
              key,
              description: key,
            })),
          })
        if (path === '/api/v1/semantic/models') return jsonResponse(models)
        return jsonResponse({ items: [] })
      })
      await renderApp(`/documents/${id}`)
      const dialog = await screen.findByRole('dialog', { name: 'Prompts' })
      // Without an answer to the parent the child's list is not narrowed.
      expect(await within(dialog).findByRole('radio', { name: 'all' })).toBeVisible()
      await user.click(await within(dialog).findByRole('radio', { name: 'paid' }))
      await user.click(await within(dialog).findByRole('radio', { name: 'south' }))
      expect(within(dialog).getByRole('radio', { name: 'south' })).toBeChecked()
      expect(semantic).toContainEqual(
        expect.objectContaining({
          dimensions: [{ field: 'orders.region' }],
          filters: [{ field: 'orders.status', op: 'eq', values: ['paid'] }],
        }),
      )
      expect(await axeViolations()).toEqual([])
      // A new parent answer: the child's answer is not on the new list, so it is cleared.
      await user.click(within(dialog).getByRole('radio', { name: 'open' }))
      expect(await within(dialog).findByRole('radio', { name: 'east' })).not.toBeChecked()
      expect(within(dialog).queryByRole('radio', { name: 'south' })).not.toBeInTheDocument()
      expect(within(dialog).getByRole('button', { name: 'Run' })).toBeDisabled()
    })

    it('lets an author pick what a prompt depends on', async () => {
      const user = userEvent.setup()
      const fetchMock = setup(definition([country, { ...city, dependsOn: undefined }], []))
      globalThis.history.replaceState(null, '', '/?p.p1=paid&p.p2=north')
      await renderApp(`/documents/${id}?p.p1=paid&p.p2=north`)
      await user.click(await screen.findByRole('button', { name: 'Prompts' }))
      const dialog = await screen.findByRole('dialog', { name: 'Prompts' })
      await user.click(within(dialog).getByRole('button', { name: 'Region' }))
      const select = within(dialog).getByRole('combobox', { name: 'Depends on' })
      expect(
        within(select)
          .getAllByRole('option')
          .map((o) => o.textContent),
      ).toEqual(['None (independent list)', 'Status'])
      await user.selectOptions(select, 'p1')
      expect(select).toHaveValue('p1')
      expect(await axeViolations()).toEqual([])
      expect(fetchMock).toHaveBeenCalled()
    })
  })
})
