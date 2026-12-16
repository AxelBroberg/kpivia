// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { LineageGraph, LineageImpact } from '@/api/lineage'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const node = (id: string, kind: LineageGraph['nodes'][number]['kind'], name: string) => ({
  id,
  kind,
  name,
})

const orders = node('table:ds:public.orders', 'table', 'public.orders')
const model = node('model:m1', 'model', 'Orders')
const revenue = node('measure:m1.revenue', 'measure', 'Revenue')
const question = node('question:q1', 'question', 'Revenue by status')
const sqlQuestion = node('question:q2', 'question', 'Raw orders')
const dashboard = node('dashboard:d1', 'dashboard', 'Sales')

const edge = (from: string, to: string, best = false) => ({
  from,
  to,
  relation: 'reads' as const,
  confidence: best ? ('best_effort' as const) : ('exact' as const),
  score: best ? 0.7 : 1,
})

const overview: LineageGraph = {
  nodes: [orders, model, revenue, question, sqlQuestion, dashboard],
  edges: [edge(orders.id, model.id), edge(model.id, revenue.id), edge(revenue.id, question.id)],
  truncated: false,
}

const focused: LineageGraph = {
  focus: model.id,
  nodes: [orders, model, revenue, question],
  edges: [edge(orders.id, model.id), edge(model.id, revenue.id), edge(revenue.id, question.id)],
  truncated: false,
}

const impact: LineageImpact = {
  root: model,
  counts: { measure: 1, question: 2, dashboard: 1 },
  affected: [
    { node: revenue, distance: 1, confidence: 'exact', score: 1 },
    { node: question, distance: 2, confidence: 'exact', score: 1 },
    { node: sqlQuestion, distance: 1, confidence: 'best_effort', score: 0.7 },
    { node: dashboard, distance: 3, confidence: 'exact', score: 1 },
  ],
}

function panel(name: string): HTMLElement {
  const section = screen.getByRole('heading', { name }).closest('section')
  if (!section) throw new Error(`no panel ${name}`)
  return section
}

function handlers(extra: Parameters<typeof mockApi>[0] = {}) {
  return {
    'GET /api/v1/lineage': (req: Request) =>
      jsonResponse(new URL(req.url).searchParams.has('focus') ? focused : overview),
    'GET /api/v1/lineage/impact': () => jsonResponse(impact),
    ...extra,
  }
}

describe('lineage', () => {
  it('lists objects, filters them and opens one', async () => {
    mockApi(handlers())
    const { container } = await renderApp('/lineage')
    expect(await screen.findByText('Revenue by status')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.type(screen.getByRole('searchbox', { name: 'Search objects' }), 'raw')
    expect(screen.queryByText('Revenue by status')).toBeNull()
    expect(screen.getByText('Raw orders')).toBeVisible()
  })

  it('shows the graph, neighbours and impact with best-effort confidence', async () => {
    mockApi(handlers())
    const { container } = await renderApp(`/lineage?focus=${model.id}`)
    const graph = await screen.findByRole('group', { name: 'Lineage graph' })
    expect(within(graph).getByRole('button', { name: 'Model: Orders' })).toHaveAttribute(
      'aria-current',
      'true',
    )
    expect(within(graph).getByRole('button', { name: 'Table: public.orders' })).toBeVisible()

    const dependsOn = panel('Depends on')
    expect(within(dependsOn).getByText('public.orders')).toBeVisible()
    const usedBy = panel('Used by')
    expect(within(usedBy).getByText('Revenue')).toBeVisible()

    expect(await screen.findByText('Best effort 70%')).toBeVisible()
    expect(screen.getByText('2 questions')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('refocuses when a node is chosen', async () => {
    mockApi(handlers())
    await renderApp(`/lineage?focus=${model.id}`)
    const graph = await screen.findByRole('group', { name: 'Lineage graph' })
    await userEvent
      .setup()
      .click(within(graph).getByRole('button', { name: 'Table: public.orders' }))
    expect(await screen.findByRole('heading', { name: 'Table: public.orders' })).toBeVisible()
  })

  it('says so when the object is not found or hidden', async () => {
    mockApi(handlers({ 'GET /api/v1/lineage': () => problemResponse(404, 'Not found') }))
    await renderApp('/lineage?focus=question:gone')
    expect(await screen.findByText('Object not found')).toBeVisible()
  })

  it('shows an empty state without objects', async () => {
    mockApi(
      handlers({
        'GET /api/v1/lineage': () => jsonResponse({ nodes: [], edges: [], truncated: false }),
      }),
    )
    await renderApp('/lineage')
    expect(await screen.findByText('Nothing to show yet')).toBeVisible()
  })
  it('shows certification, deprecation and stale signals with their sources', async () => {
    const deprecatedModel = {
      ...model,
      quality: { certified: true, deprecated: true, contact: 'finance@example.com' },
    }
    const builtOn = {
      ...question,
      quality: { deprecatedUpstream: [model.id], staleUpstream: [model.id] },
    }
    const signalled: LineageGraph = {
      ...focused,
      focus: question.id,
      nodes: [orders, deprecatedModel, revenue, builtOn],
    }
    mockApi(handlers({ 'GET /api/v1/lineage': () => jsonResponse(signalled) }))
    const { container } = await renderApp(`/lineage?focus=${question.id}`)
    const graph = await screen.findByRole('group', { name: 'Lineage graph' })
    expect(
      within(graph).getByRole('button', { name: /Model: Orders \(Deprecated, Certified\)/ }),
    ).toBeVisible()
    expect(screen.getByText('Built on deprecated: Orders')).toBeVisible()
    expect(screen.getByText('Built on stale data: Orders')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })
})
