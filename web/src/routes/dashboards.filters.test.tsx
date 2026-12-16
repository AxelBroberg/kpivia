// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const q1 = '0190f2f0-0000-7000-8000-0000000000a1'
const q2 = '0190f2f0-0000-7000-8000-0000000000a2'
const m1 = '0190f2f0-0000-7000-8000-0000000000b1'
const m2 = '0190f2f0-0000-7000-8000-0000000000b2'

const dashboard = {
  id,
  kind: 'dashboard',
  collectionId: null,
  name: 'Sales overview',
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
        title: 'Revenue',
        questionId: q1,
        x: 0,
        y: 0,
        w: 6,
        h: 4,
      },
      {
        id: 'c2',
        tab: 't1',
        type: 'question',
        title: 'Customers',
        questionId: q2,
        x: 6,
        y: 0,
        w: 6,
        h: 4,
      },
    ],
    filters: [
      {
        id: 'region',
        label: 'Region',
        type: 'text',
        op: 'in',
        mappings: [
          { modelId: m1, field: 'orders.region' },
          { modelId: m2, field: 'customers.country' },
        ],
      },
    ],
  },
}

const question = (qid: string, modelId: string, measure: string) => ({
  id: qid,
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
    modelId,
    query: { measures: [measure], filters: [{ field: 'orders.year', op: 'eq', values: [2026] }] },
    visualisation: { type: 'table' },
  },
})

const result = {
  columns: [{ name: 'v', type: 'number' }],
  data: [[1]],
  rowCount: 1,
  truncated: false,
}

const queries: { filters: unknown }[] = []

async function route(req: Request) {
  const url = new URL(req.url)
  if (url.pathname === `/api/v1/dashboards/${id}`) return jsonResponse(dashboard)
  if (url.pathname === `/api/v1/questions/${q1}`)
    return jsonResponse(question(q1, m1, 'orders.revenue'))
  if (url.pathname === `/api/v1/questions/${q2}`)
    return jsonResponse(question(q2, m2, 'customers.count'))
  if (url.pathname === '/api/v1/semantic/query') {
    const body = (await req.json()) as { query: { filters?: unknown } }
    queries.push({ filters: body.query.filters })
    return jsonResponse(result)
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  queries.length = 0
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('dashboard filters', () => {
  it(
    'adds each model its own mapped field when a value is entered',
    { timeout: 20_000 },
    async () => {
      const user = userEvent.setup()
      await renderApp(`/dashboards/${id}`)
      await screen.findByRole('heading', { level: 1, name: 'Sales overview' })
      // Unfiltered first: the questions' own filters only.
      await waitFor(() => {
        expect(queries).toHaveLength(2)
      })
      expect(queries.every((q) => (q.filters as unknown[]).length === 1)).toBe(true)

      const input = await screen.findByLabelText(/Region/)
      await user.type(input, 'EU, US{Enter}')
      await waitFor(() => {
        expect(queries).toHaveLength(4)
      })
      const added = queries
        .slice(2)
        .map((q) => (q.filters as { field: string }[]).map((f) => f.field))
      expect(added).toContainEqual(['orders.year', 'orders.region'])
      expect(added).toContainEqual(['orders.year', 'customers.country'])
      expect(await axeViolations()).toEqual([])
    },
  )
})
