// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { SemanticModel } from '@/api/semantic'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const orders: SemanticModel = {
  id: '01936b2e-0000-7000-8000-0000000000a1',
  version: 3,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-10T00:00:00Z',
  model: {
    name: 'orders',
    label: 'Orders',
    data_source: 'dw',
    table: { schema: 'shop', name: 'orders' },
    primary_key: ['id'],
    certified: true,
    dimensions: [
      { name: 'id', type: 'integer' },
      { name: 'status', type: 'string' },
    ],
    measures: [
      { name: 'revenue', agg: 'sum', column: 'amount' },
      {
        name: 'completed_revenue',
        agg: 'sum',
        column: 'amount',
        filters: [{ dimension: 'status', op: 'eq', values: ['completed'] }],
      },
    ],
  },
}

const compiled = {
  sql: 'SELECT SUM("orders"."amount") AS "orders.revenue" FROM "shop"."orders" "orders"',
  parameters: [],
  columns: [{ name: 'orders.revenue', field: 'orders.revenue', kind: 'measure', type: 'decimal' }],
}

describe('models list', () => {
  it('lists models with their fields and is accessible', async () => {
    mockApi({ 'GET /api/v1/semantic/models': () => jsonResponse([orders]) })
    await renderApp('/models')

    expect(await screen.findByRole('heading', { level: 1, name: 'Models' })).toBeVisible()
    const row = (await screen.findByRole('link', { name: 'Orders' })).closest('tr')
    expect(row).not.toBeNull()
    expect(within(row as HTMLElement).getByText('Certified')).toBeVisible()
    expect(within(row as HTMLElement).getByText('dw')).toBeVisible()
    expect(await axeViolations()).toEqual([])
  })

  it('invites to create the first model', async () => {
    mockApi({ 'GET /api/v1/semantic/models': () => jsonResponse([]) })
    await renderApp('/models')
    expect(await screen.findByRole('heading', { name: 'No models yet' })).toBeVisible()
    expect(screen.getAllByRole('link', { name: 'New model' }).length).toBeGreaterThan(0)
  })
})

describe('model editor', () => {
  it('creates a model without YAML, with live checks and SQL preview', async () => {
    const created: SemanticModel = {
      ...orders,
      id: '01936b2e-0000-7000-8000-0000000000b2',
      version: 1,
    }
    const fetchMock = mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse([]),
      'POST /api/v1/semantic/validate': () => jsonResponse({ valid: true, issues: [] }),
      'POST /api/v1/semantic/compile': () => jsonResponse(compiled),
      'POST /api/v1/semantic/models': () => jsonResponse(created, 201),
      [`GET /api/v1/semantic/models/${created.id}`]: () => jsonResponse(created),
    })
    const { router } = await renderApp('/models/new')
    const user = userEvent.setup()

    expect(await screen.findByRole('heading', { level: 1, name: 'New model' })).toBeVisible()
    await user.type(screen.getByLabelText('Name'), 'orders')
    await user.type(screen.getByLabelText('Data source'), 'dw')
    await user.type(screen.getByLabelText('Table name'), 'orders')

    await user.click(screen.getByRole('tab', { name: /Measures/ }))
    await user.click(screen.getByRole('button', { name: 'Add measure' }))
    const measure = screen.getByRole('region', { name: 'measure_1' })
    await user.clear(within(measure).getByLabelText('Name'))
    await user.type(within(measure).getByLabelText('Name'), 'revenue')
    await user.selectOptions(within(measure).getByLabelText('Aggregation'), 'sum')
    await user.type(within(measure).getByLabelText('Column'), 'amount')

    expect(await screen.findByText('No problems found.')).toBeVisible()
    expect(await screen.findByText(/SUM\("orders"\."amount"\)/)).toBeVisible()
    expect(await axeViolations()).toEqual([])

    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/models/${created.id}`)
    })
    const post = fetchMock.mock.calls
      .map(([input]) => input as Request)
      .find((r) => r.method === 'POST' && r.url.endsWith('/api/v1/semantic/models'))
    // Empty optional fields are left out.
    expect(await post?.json()).toEqual({
      name: 'orders',
      data_source: 'dw',
      table: { name: 'orders' },
      measures: [{ name: 'revenue', agg: 'sum', column: 'amount' }],
    })
  })

  it('fills in dimensions and measures for a table linked from its data source', async () => {
    const source = { id: 'ds1', name: 'Webi Extract', kind: 'uploads' }
    const columns = [
      { name: 'Region', type: 'string', databaseType: 'VARCHAR', pii: false, semanticType: '' },
      { name: 'Amount', type: 'decimal', databaseType: 'DOUBLE', pii: false, semanticType: '' },
    ]
    mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse([]),
      'GET /api/v1/datasources': () => jsonResponse({ items: [source] }),
      'GET /api/v1/datasource-kinds': () =>
        jsonResponse({ items: [{ kind: 'uploads', dialect: 'duckdb' }] }),
      'GET /api/v1/datasources/ds1/catalog': () =>
        jsonResponse({
          tables: [
            { id: 't1', schema: 'main', name: 'sales', primaryKey: [], columns },
            { id: 't2', schema: 'main', name: 'stock', primaryKey: [], columns: [columns[0]] },
          ],
        }),
      'POST /api/v1/semantic/validate': () => jsonResponse({ valid: true, issues: [] }),
      'POST /api/v1/semantic/compile': () => jsonResponse(compiled),
    })
    await renderApp('/models/new?source=Webi%20Extract&table=sales')
    const user = userEvent.setup()

    expect(await screen.findByText(/were filled in from the table/)).toBeVisible()
    expect(screen.getByLabelText('Name')).toHaveValue('sales')
    expect(screen.getByLabelText('Data source')).toHaveValue('Webi Extract')
    expect(screen.getByLabelText('Table name')).toHaveValue('sales')
    expect(screen.getByRole('tab', { name: 'Dimensions (1)' })).toBeVisible()
    expect(screen.getByRole('tab', { name: 'Measures (2)' })).toBeVisible()
    expect(await axeViolations()).toEqual([])

    // Every column is ticked; unticking takes it out, ticking puts it back.
    const list = screen.getByRole('region', { name: 'Columns to include' })
    expect(within(list).getByRole('checkbox', { name: 'Region' })).toBeChecked()
    await user.click(within(list).getByRole('checkbox', { name: 'Amount' }))
    expect(screen.getByRole('tab', { name: 'Measures (1)' })).toBeVisible()
    await user.click(within(list).getByRole('button', { name: 'Remove all' }))
    expect(within(list).getByText(/0 of 2 included/)).toBeVisible()
    await user.click(within(list).getByRole('button', { name: 'Include all' }))
    expect(screen.getByRole('tab', { name: 'Measures (2)' })).toBeVisible()
    expect(screen.getByRole('tab', { name: 'Dimensions (1)' })).toBeVisible()

    // The list follows the picked table.
    await user.selectOptions(screen.getByLabelText('Table name'), 'stock')
    expect(await screen.findByRole('tab', { name: 'Measures (1)' })).toBeVisible()
    expect(screen.getByLabelText('Name')).toHaveValue('stock')

    // Typing the name is still possible.
    await user.click(screen.getByRole('button', { name: 'Type the table name instead' }))
    expect(screen.getByLabelText('Schema')).toHaveValue('main')
  })

  it('takes every column of an SQL query too', async () => {
    mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse([]),
      'GET /api/v1/datasources': () =>
        jsonResponse({ items: [{ id: 'ds1', name: 'dw', kind: 'postgres' }] }),
      'GET /api/v1/datasource-kinds': () =>
        jsonResponse({ items: [{ kind: 'postgres', dialect: 'postgres' }] }),
      'GET /api/v1/datasources/ds1/catalog': () => jsonResponse({ tables: [] }),
      'POST /api/v1/queries': () =>
        jsonResponse({
          columns: [
            { name: 'region', type: 'string' },
            { name: 'amount', type: 'decimal' },
          ],
          rows: [],
        }),
      'POST /api/v1/semantic/validate': () => jsonResponse({ valid: true, issues: [] }),
      'POST /api/v1/semantic/compile': () => jsonResponse(compiled),
    })
    await renderApp('/models/new')
    const user = userEvent.setup()
    await screen.findByRole('option', { name: 'dw' })
    await user.selectOptions(screen.getByLabelText('Data source'), 'dw')
    await user.click(screen.getByRole('radio', { name: 'SQL query' }))
    await user.click(screen.getByRole('button', { name: 'Get the columns from the query' }))
    expect(await screen.findByRole('tab', { name: 'Dimensions (1)' })).toBeVisible()
    expect(screen.getByRole('checkbox', { name: 'amount' })).toBeChecked()
  })

  it('shows validation problems from saving and keeps measure filters', async () => {
    mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse([orders]),
      [`GET /api/v1/semantic/models/${orders.id}`]: () => jsonResponse(orders),
      'POST /api/v1/semantic/validate': () => jsonResponse({ valid: true, issues: [] }),
      'POST /api/v1/semantic/compile': () => jsonResponse(compiled),
      [`PUT /api/v1/semantic/models/${orders.id}`]: () =>
        problemResponse(422, 'Unprocessable Entity', {
          code: 'invalid_model',
          issues: [{ severity: 'error', path: 'dimensions[1].type', message: 'unknown type' }],
        }),
    })
    await renderApp(`/models/${orders.id}`)
    const user = userEvent.setup()

    expect(await screen.findByRole('heading', { level: 1, name: 'Orders' })).toBeVisible()
    await user.click(screen.getByRole('tab', { name: /Measures/ }))
    expect(screen.getByText(/Has 1 filter\(s\) on status/)).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText('dimensions[1].type')).toBeVisible()
    expect(screen.getByText('unknown type')).toBeVisible()
  })
  it('previews the impact before saving and saves after confirming', async () => {
    const preview = {
      changes: [
        {
          node: `measure:${orders.id}.revenue`,
          kind: 'measure',
          name: 'revenue',
          change: 'removed',
        },
      ],
      affected: [
        {
          node: {
            id: 'question:q1',
            kind: 'question',
            name: 'Revenue by status',
            owner: 'Ada Lovelace',
          },
          distance: 1,
          confidence: 'exact',
          score: 1,
        },
      ],
      counts: { question: 1 },
      certified: false,
      blocked: false,
    }
    const fetchMock = mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse([orders]),
      [`GET /api/v1/semantic/models/${orders.id}`]: () => jsonResponse(orders),
      'POST /api/v1/semantic/validate': () => jsonResponse({ valid: true, issues: [] }),
      'POST /api/v1/semantic/compile': () => jsonResponse(compiled),
      'POST /api/v1/lineage/preview': () => jsonResponse(preview),
      [`PUT /api/v1/semantic/models/${orders.id}`]: () => jsonResponse(orders),
    })
    await renderApp(`/models/${orders.id}`)
    const user = userEvent.setup()
    await screen.findByRole('heading', { level: 1, name: 'Orders' })
    await user.click(screen.getByRole('button', { name: 'Save' }))

    const dialog = await screen.findByRole('dialog', { name: 'This change affects other content' })
    expect(within(dialog).getByText('Revenue by status')).toBeVisible()
    expect(within(dialog).getByText('owned by Ada Lovelace')).toBeVisible()
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === 'PUT')).toBe(false)

    await user.click(within(dialog).getByRole('button', { name: 'Save anyway' }))
    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === 'PUT')).toBe(true)
    })
  })

  it('does not allow saving when the instance blocks the change', async () => {
    mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse([orders]),
      [`GET /api/v1/semantic/models/${orders.id}`]: () => jsonResponse(orders),
      'POST /api/v1/semantic/validate': () => jsonResponse({ valid: true, issues: [] }),
      'POST /api/v1/semantic/compile': () => jsonResponse(compiled),
      'POST /api/v1/lineage/preview': () =>
        jsonResponse({ changes: [], affected: [], counts: {}, certified: true, blocked: true }),
    })
    await renderApp(`/models/${orders.id}`)
    const user = userEvent.setup()
    await screen.findByRole('heading', { level: 1, name: 'Orders' })
    await user.click(screen.getByRole('button', { name: 'Save' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/does not allow breaking changes/)).toBeVisible()
    expect(within(dialog).getByRole('button', { name: 'Save anyway' })).toBeDisabled()
  })
})
