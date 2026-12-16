// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, problemResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const q1 = '0190f2f0-0000-7000-8000-0000000000a1'
const m1 = '0190f2f0-0000-7000-8000-0000000000b1'
const tableId = '0190f2f0-0000-7000-8000-0000000000c1'

const dashboard = {
  id,
  kind: 'dashboard',
  collectionId: null,
  name: 'Forecast',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
  definition: {
    schemaVersion: 1,
    tabs: [{ id: 't1', name: 'Overview' }],
    cards: [
      {
        id: 'c1',
        tab: 't1',
        type: 'question',
        title: 'Forecast',
        questionId: q1,
        x: 0,
        y: 0,
        w: 6,
        h: 4,
      },
      {
        id: 'c2',
        tab: 't1',
        type: 'input_form',
        title: 'Add region',
        inputTableId: tableId,
        x: 6,
        y: 0,
        w: 6,
        h: 6,
      },
      {
        id: 'c3',
        tab: 't1',
        type: 'input_table',
        title: 'Regions',
        inputTableId: tableId,
        x: 0,
        y: 6,
        w: 12,
        h: 6,
      },
    ],
    parameters: [
      { id: 'g', label: 'Growth', key: 'sales.growth', default: 0.05, min: 0, max: 1, step: 0.01 },
      { id: 'o', label: 'Other', key: 'other.thing', default: 1 },
    ],
  },
}

const question = {
  id: q1,
  kind: 'question',
  collectionId: null,
  name: 'Q',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
  definition: {
    kind: 'semantic',
    modelId: m1,
    query: { measures: ['sales.forecast'] },
    visualisation: { type: 'table' },
  },
}

const table = {
  id: tableId,
  slug: 'regions',
  name: 'Regions',
  description: '',
  columns: [
    { name: 'region', label: 'Region', type: 'text', required: true },
    { name: 'amount', label: 'Amount', type: 'number', min: 0 },
    { name: 'approved', type: 'boolean', restricted: true },
  ],
  readScope: 'all',
  writeScope: 'own',
  retentionDays: null,
  version: 1,
  level: 'edit',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

let rowVersion = 1
let updateStatus = 200
const posted: unknown[] = []
const put: unknown[] = []
const queries: { parameters?: unknown }[] = []

async function route(req: Request) {
  const url = new URL(req.url)
  if (url.pathname === `/api/v1/dashboards/${id}`) return jsonResponse(dashboard)
  if (url.pathname === `/api/v1/questions/${q1}`) return jsonResponse(question)
  if (/^\/api\/v1\/dashboards\/[^/]+\/cards\/[^/]+\/run$/.test(url.pathname)) {
    const body = (await req.json()) as { parameters?: { id: string; value: number }[] }
    // Parameters go by ID; shown here as the model key they set.
    queries.push({
      parameters: body.parameters
        ? Object.fromEntries(
            body.parameters.map((p) => [p.id === 'g' ? 'sales.growth' : p.id, p.value]),
          )
        : undefined,
    })
    return jsonResponse({
      columns: [{ name: 'v', type: 'number' }],
      data: [[1]],
      rowCount: 1,
      truncated: false,
    })
  }
  if (url.pathname === `/api/v1/input-tables/${tableId}`) return jsonResponse(table)
  if (url.pathname === `/api/v1/input-tables/${tableId}/rows`) {
    if (req.method === 'POST') {
      posted.push(await req.json())
      return jsonResponse(
        { id: 'r2', values: {}, ownerId: null, version: 1, createdAt: 'x', updatedAt: 'x' },
        201,
      )
    }
    return jsonResponse({
      items: [
        {
          id: 'r1',
          values: { region: 'north', amount: 10 },
          ownerId: null,
          version: rowVersion,
          createdAt: '2026-01-01T00:00:00Z',
          updatedAt: '2026-01-01T00:00:00Z',
        },
      ],
    })
  }
  if (url.pathname === `/api/v1/input-tables/${tableId}/rows/r1` && req.method === 'PUT') {
    put.push(await req.json())
    if (updateStatus === 409) return problemResponse(409, 'changed by someone else')
    return jsonResponse({
      id: 'r1',
      values: {},
      ownerId: null,
      version: 2,
      createdAt: 'x',
      updatedAt: 'x',
    })
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  queries.length = 0
  posted.length = 0
  put.length = 0
  rowVersion = 1
  updateStatus = 200
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('dashboard input widgets', () => {
  it(
    'sends changed what-if parameters only to questions of that model',
    { timeout: 20_000 },
    async () => {
      await renderApp(`/dashboards/${id}`)
      await screen.findByRole('heading', { level: 1, name: 'Forecast' })
      await waitFor(() => {
        expect(queries).toHaveLength(1)
      })
      expect(queries[0]?.parameters).toBeUndefined()

      const growth = await screen.findByLabelText('Growth', { selector: 'input[type=number]' })
      fireEvent.change(growth, { target: { value: '0.3' } })
      fireEvent.blur(growth)
      await waitFor(() => {
        expect(queries).toHaveLength(2)
      })
      expect(queries[1]?.parameters).toEqual({ 'sales.growth': 0.3 })

      // Out-of-range input is clamped to the declared maximum.
      const again = await screen.findByLabelText('Growth', { selector: 'input[type=number]' })
      fireEvent.change(again, { target: { value: '7' } })
      fireEvent.blur(again)
      await waitFor(() => {
        expect(queries).toHaveLength(3)
      })
      expect(queries[2]?.parameters).toEqual({ 'sales.growth': 1 })
    },
  )

  it(
    'validates and saves a new row from the form, without restricted columns',
    { timeout: 20_000 },
    async () => {
      const user = userEvent.setup()
      await renderApp(`/dashboards/${id}`)
      const form = await screen.findByRole('button', { name: 'Add row' })
      expect(screen.queryByLabelText('approved')).toBeNull()

      await user.click(form)
      expect(await screen.findByText('This value is required.')).toBeTruthy()
      expect(posted).toHaveLength(0)

      const regionInput = screen.getAllByLabelText(/Region/, { selector: 'input' })[0]
      if (!regionInput) throw new Error('no region input')
      await user.type(regionInput, 'south')
      await user.click(screen.getByRole('button', { name: 'Add row' }))
      await waitFor(() => {
        expect(posted).toEqual([{ values: { region: 'south' } }])
      })
      expect(await screen.findByText('Saved.')).toBeTruthy()
    },
  )

  it('edits a row with its version and handles a conflict', { timeout: 20_000 }, async () => {
    const user = userEvent.setup()
    updateStatus = 409
    await renderApp(`/dashboards/${id}`)
    const grid = await screen.findByRole('table', { name: 'Regions' })
    expect(within(grid).getByText('north')).toBeTruthy()
    await user.click(within(grid).getByRole('button', { name: 'Edit' }))
    const amount = within(grid).getAllByLabelText(/Amount/)[0]
    if (!amount) throw new Error('no amount input')
    await user.clear(amount)
    await user.type(amount, '12')
    await user.click(within(grid).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(put).toEqual([{ values: { region: 'north', amount: 12 }, version: 1 }])
    })
    expect(await screen.findByText(/Someone else changed this row/)).toBeTruthy()
    expect(await axeViolations()).toEqual([])
    await user.click(screen.getByRole('button', { name: 'Reload' }))
    await waitFor(() => {
      expect(screen.queryByText(/Someone else changed this row/)).toBeNull()
    })
  })
})
