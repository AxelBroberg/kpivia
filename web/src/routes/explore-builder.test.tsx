// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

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
        { name: 'country', label: 'Country', type: 'string' },
        { name: 'created_at', label: 'Order date', type: 'timestamp' },
      ],
      measures: [
        { name: 'revenue', label: 'Revenue', agg: 'sum' },
        { name: 'order_count', label: 'Order count', agg: 'count' },
      ],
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

function bodies(fetchMock: ReturnType<typeof mockApi>) {
  return Promise.all(
    fetchMock.mock.calls
      .map(([input]) => input as Request)
      .filter((r) => r.method === 'POST' && new URL(r.url).pathname === '/api/v1/semantic/query')
      .map((r) => r.clone().json() as Promise<{ query: Record<string, unknown> }>),
  )
}

describe('query builder page', () => {
  it('links to the builder from Explore', async () => {
    await renderApp('/explore')
    expect(await screen.findByRole('link', { name: /Open the query builder/ })).toHaveAttribute(
      'href',
      '/explore/builder',
    )
  })

  it('builds a grouped, filtered chart without SQL', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse(models),
      'POST /api/v1/semantic/query': () => jsonResponse(result),
    })
    const { container } = await renderApp('/explore/builder')
    expect(await screen.findByRole('heading', { level: 1, name: 'Query builder' })).toBeVisible()
    expect(await screen.findByText('Pick something to see a chart')).toBeVisible()

    await user.click(await screen.findByRole('checkbox', { name: 'Revenue' }))
    await user.selectOptions(
      screen.getByRole('combobox', { name: 'Add a grouping…' }),
      'orders.status',
    )
    expect(await screen.findByText('2 rows in 5 ms')).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Add a filter' }))
    await user.selectOptions(screen.getByRole('combobox', { name: 'Condition for Status' }), 'in')
    await user.type(screen.getByRole('textbox', { name: 'Value for Status' }), 'paid, refunded')

    await waitFor(async () => {
      const all = await bodies(fetchMock)
      expect(all.at(-1)?.query).toMatchObject({
        measures: ['orders.revenue'],
        dimensions: [{ field: 'orders.status' }],
        filters: [{ field: 'orders.status', op: 'in', values: ['paid', 'refunded'] }],
        limit: 1000,
      })
    })
    expect(await axeViolations(container)).toEqual([])
  })

  it('drills into a value by another dimension', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse(models),
      'POST /api/v1/semantic/query': () => jsonResponse(result),
    })
    await renderApp('/explore/builder')
    await user.click(await screen.findByRole('checkbox', { name: 'Revenue' }))
    await user.selectOptions(
      screen.getByRole('combobox', { name: 'Add a grouping…' }),
      'orders.status',
    )
    await screen.findByText('2 rows in 5 ms')
    await user.selectOptions(await screen.findByLabelText('Drill into this Status'), 'refunded')
    await user.selectOptions(screen.getByLabelText('and break it down by'), 'orders.country')
    await user.click(screen.getByRole('button', { name: 'Drill in' }))
    await waitFor(async () => {
      const last = (await bodies(fetchMock)).at(-1)?.query
      expect(last).toMatchObject({
        dimensions: [{ field: 'orders.country' }],
        filters: [{ field: 'orders.status', op: 'eq', values: ['refunded'] }],
      })
    })
  })

  it('explains a missing permission', async () => {
    mockApi({
      'GET /api/v1/semantic/models': () => problemResponse(403, 'Forbidden'),
    })
    await renderApp('/explore/builder')
    expect(await screen.findByText(/query\.builder/)).toBeVisible()
  })
})
