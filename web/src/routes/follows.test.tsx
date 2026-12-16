// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { Follow, ScheduleSettings } from '@/api/schedules'
import type { SemanticModel } from '@/api/semantic'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp, testUser } from '@/test/render'

const settings: ScheduleSettings = {
  emailEnabled: true,
  sendAsOwnerAllowed: false,
  maxRecipients: 50,
}

const orders: SemanticModel = {
  id: '01936b2e-0000-7000-8000-0000000000a1',
  version: 1,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-10T00:00:00Z',
  model: {
    name: 'orders',
    label: 'Orders',
    data_source: 'dw',
    dimensions: [
      { name: 'created_at', type: 'timestamp', label: 'Created' },
      { name: 'status', type: 'string' },
    ],
    measures: [{ name: 'revenue', agg: 'sum', column: 'amount', label: 'Revenue' }],
  },
}

const follow: Follow = {
  id: '01940000-0000-7000-8000-0000000000f1',
  ownerId: testUser.id,
  name: 'Revenue digest',
  measure: 'orders.revenue',
  timeDimension: 'orders.created_at',
  filters: [],
  segments: [],
  dimensions: [],
  frequency: 'weekly',
  hour: 7,
  timezone: 'Europe/Stockholm',
  sendAsOwner: false,
  enabled: true,
  nextRunAt: '2026-12-21T06:00:00Z',
  lastRunAt: null,
  recipients: [{ id: 'r1', kind: 'user', userId: testUser.id, label: 'Ada', unsubscribed: false }],
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
}

function bodies(fetchMock: ReturnType<typeof mockApi>, method: string, path: string) {
  return fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)
}

describe('followed metrics', () => {
  it('lists follows with no axe violations and queues a digest', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi({
      'GET /api/v1/schedule/settings': () => jsonResponse(settings),
      'GET /api/v1/subscriptions': () => jsonResponse({ items: [] }),
      'GET /api/v1/follows': () => jsonResponse({ items: [follow] }),
      'GET /api/v1/delivery-channels': () => jsonResponse({ items: [] }),
      'GET /api/v1/users': () => jsonResponse([testUser]),
      [`POST /api/v1/follows/${follow.id}/send`]: () => new Response(null, { status: 202 }),
    })
    const { container } = await renderApp('/schedules')
    await user.click(await screen.findByRole('tab', { name: 'Followed metrics' }))
    expect(await screen.findByText('Revenue digest')).toBeInTheDocument()
    expect(screen.getByText('Weekly')).toBeInTheDocument()
    expect(screen.getByText('1 recipient')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    await user.click(screen.getByRole('button', { name: 'Send Revenue digest now' }))
    await waitFor(() => {
      expect(bodies(fetchMock, 'POST', `/api/v1/follows/${follow.id}/send`)).toHaveLength(1)
    })
  })

  it('follows a metric chosen from the semantic layer', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi({
      'GET /api/v1/schedule/settings': () => jsonResponse(settings),
      'GET /api/v1/subscriptions': () => jsonResponse({ items: [] }),
      'GET /api/v1/follows': () => jsonResponse({ items: [] }),
      'GET /api/v1/delivery-channels': () => jsonResponse({ items: [] }),
      'GET /api/v1/users': () => jsonResponse([testUser]),
      'GET /api/v1/semantic/models': () => jsonResponse([orders]),
      'POST /api/v1/follows': () => jsonResponse(follow, 201),
    })
    await renderApp('/schedules')
    await user.click(await screen.findByRole('tab', { name: 'Followed metrics' }))
    const [addButton] = await screen.findAllByRole('button', { name: 'Follow a metric' })
    if (!addButton) throw new Error('no add button')
    await user.click(addButton)
    const dialog = await screen.findByRole('dialog')
    expect(await axeViolations(dialog)).toEqual([])
    const save = within(dialog).getByRole('button', { name: 'Save' })
    expect(save).toBeDisabled()

    await user.type(within(dialog).getByLabelText('Name'), 'Revenue digest')
    await user.selectOptions(within(dialog).getByLabelText('Metric'), 'orders.revenue')
    await user.selectOptions(within(dialog).getByLabelText('Time dimension'), 'orders.created_at')
    // Only date and timestamp dimensions are offered as the time dimension.
    expect(
      within(within(dialog).getByLabelText('Time dimension'))
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Choose…', 'Orders: Created'])
    await user.selectOptions(within(dialog).getByLabelText('Frequency'), 'daily')
    await user.click(save)

    await waitFor(() => {
      expect(bodies(fetchMock, 'POST', '/api/v1/follows')).toHaveLength(1)
    })
    const body = (await bodies(fetchMock, 'POST', '/api/v1/follows')[0]?.json()) as Record<
      string,
      unknown
    >
    expect(body).toMatchObject({
      name: 'Revenue digest',
      measure: 'orders.revenue',
      timeDimension: 'orders.created_at',
      frequency: 'daily',
      recipients: [],
    })
  })
})

describe('digest preferences page', () => {
  const prefs = {
    name: 'Revenue digest',
    measure: 'orders.revenue',
    frequency: 'daily',
    defaultFrequency: 'daily',
    unsubscribed: false,
    allowedFrequencies: ['daily', 'weekly', 'monthly'],
  }

  it('changes the frequency and unsubscribes without a session', async () => {
    const user = userEvent.setup()
    let current = prefs
    const sent: unknown[] = []
    const fetchMock = mockApi({
      'POST /api/v1/digests/preferences/lookup': () => jsonResponse(current),
      'POST /api/v1/digests/preferences': async (request) => {
        const body = (await request.json()) as { action: string; frequency?: string }
        sent.push(body)
        current =
          body.action === 'unsubscribe'
            ? { ...current, unsubscribed: true }
            : { ...current, frequency: body.frequency ?? current.frequency }
        return jsonResponse(current)
      },
    })
    const { container } = await renderApp('/digests/preferences#token=abc.def', { session: null })
    expect(await screen.findByText('Revenue digest')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    await user.click(screen.getByRole('radio', { name: /Weekly/ }))
    await waitFor(() => {
      expect(screen.getByRole('radio', { name: /Weekly/ })).toBeChecked()
    })
    await user.click(screen.getByRole('button', { name: 'Unsubscribe' }))
    expect(await screen.findByRole('status')).toHaveTextContent('You are unsubscribed')
    expect(screen.getByRole('button', { name: 'Subscribe again' })).toBeInTheDocument()

    expect(sent).toEqual([
      { token: 'abc.def', action: 'frequency', frequency: 'weekly' },
      { token: 'abc.def', action: 'unsubscribe' },
    ])
    // The token never appears in a URL.
    expect(fetchMock.mock.calls.every(([r]) => !(r as Request).url.includes('abc.def'))).toBe(true)
  })

  it('says a stale link is not valid', async () => {
    mockApi({
      'POST /api/v1/digests/preferences/lookup': () => problemResponse(404, 'Not found'),
    })
    await renderApp('/digests/preferences#token=nope', { session: null })
    expect(await screen.findByText('This link is not valid any more.')).toBeInTheDocument()
  })

  it('needs a token', async () => {
    mockApi({})
    await renderApp('/digests/preferences', { session: null })
    expect(await screen.findByText('This link is not valid any more.')).toBeInTheDocument()
  })
})
