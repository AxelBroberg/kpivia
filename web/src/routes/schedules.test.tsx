// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type {
  Alert,
  DeliveryChannel,
  RefreshJob,
  ScheduleSettings,
  Subscription,
} from '@/api/schedules'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp, testUser } from '@/test/render'

const questionId = '01940000-0000-7000-8000-0000000000q1'
const channelId = '01940000-0000-7000-8000-0000000000c1'

const settings: ScheduleSettings = {
  emailEnabled: true,
  sendAsOwnerAllowed: true,
  maxRecipients: 50,
}

const subscription: Subscription = {
  id: '01940000-0000-7000-8000-0000000000a1',
  ownerId: testUser.id,
  name: 'Weekly sales',
  targetKind: 'question',
  targetId: questionId,
  cron: '0 8 * * 1',
  timezone: 'Europe/Stockholm',
  format: 'csv',
  message: '',
  sendAsOwner: false,
  enabled: true,
  nextRunAt: '2026-12-21T07:00:00Z',
  lastRunAt: null,
  recipients: [{ id: 'r1', kind: 'email', email: 'boss@example.com', label: 'boss@example.com' }],
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
}

const alert: Alert = {
  id: '01940000-0000-7000-8000-0000000000b1',
  ownerId: testUser.id,
  name: 'Low stock',
  targetKind: 'question',
  targetId: questionId,
  condition: { kind: 'threshold', column: 'stock', aggregate: 'min', op: 'lt', value: 5 },
  cron: '0 * * * *',
  timezone: 'UTC',
  repeatMinutes: 0,
  notifyOnRecovery: true,
  sendAsOwner: false,
  enabled: true,
  snoozedUntil: null,
  nextRunAt: null,
  lastRunAt: null,
  state: 'firing',
  recipients: [{ id: 'r2', kind: 'user', userId: testUser.id, label: 'Ada' }],
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
}

const channel: DeliveryChannel = {
  id: channelId,
  name: 'Ops Slack',
  kind: 'slack',
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
}

const job: RefreshJob = {
  id: '01940000-0000-7000-8000-0000000000d1',
  ownerId: testUser.id,
  name: 'Warm sales',
  kind: 'cache_warm',
  targetId: questionId,
  cron: '0 8 * * *',
  timezone: 'UTC',
  enabled: true,
  warmUserIds: [],
  cacheTtlMinutes: 0,
  destSourceId: null,
  destTable: '',
  retentionDays: 0,
  nextRunAt: null,
  lastRunAt: null,
  lastStatus: 'ok',
  lastDetail: '',
  lastRows: null,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
}

const search = {
  items: [
    {
      type: 'question',
      id: questionId,
      name: 'Sales by week',
      description: '',
      collectionId: null,
      collectionName: '',
      updatedAt: '2026-12-01T00:00:00Z',
    },
  ],
}

function handlers(overrides: Parameters<typeof mockApi>[0] = {}, opts: { admin?: boolean } = {}) {
  return {
    'GET /api/v1/schedule/settings': () => jsonResponse(settings),
    'GET /api/v1/subscriptions': () => jsonResponse({ items: [subscription] }),
    'GET /api/v1/alerts': () => jsonResponse({ items: [alert] }),
    'GET /api/v1/delivery-channels': () => jsonResponse({ items: [channel] }),
    'GET /api/v1/search': () => jsonResponse(search),
    [`GET /api/v1/questions/${questionId}`]: () =>
      jsonResponse({ id: questionId, name: 'Sales by week' }),
    ...(opts.admin === false
      ? {}
      : {
          'GET /api/v1/refresh-jobs': () => jsonResponse({ items: [job] }),
          'GET /api/v1/users': () => jsonResponse([testUser]),
        }),
    ...overrides,
  }
}

function bodies(fetchMock: ReturnType<typeof mockApi>, method: string, path: string) {
  return fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)
}

describe('schedules page', () => {
  it('lists reports with no axe violations and queues a manual run', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi(
      handlers({
        [`POST /api/v1/subscriptions/${subscription.id}/run`]: () =>
          jsonResponse({ runId: 'x' }, 202),
      }),
    )
    const { container } = await renderApp('/schedules')
    expect(await screen.findByRole('heading', { level: 1, name: 'Schedules' })).toBeInTheDocument()
    expect(await screen.findByText('Weekly sales')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    await user.click(screen.getByRole('button', { name: 'Run Weekly sales now' }))
    await waitFor(() => {
      expect(
        bodies(fetchMock, 'POST', `/api/v1/subscriptions/${subscription.id}/run`),
      ).toHaveLength(1)
    })
  })

  it('shows per-recipient outcome codes of recent runs', async () => {
    const user = userEvent.setup()
    mockApi(
      handlers({
        [`GET /api/v1/subscriptions/${subscription.id}/runs`]: () =>
          jsonResponse({
            items: [
              {
                id: 'run1',
                scheduledFor: '2026-12-14T07:00:00Z',
                trigger: 'schedule',
                status: 'partial',
                startedAt: null,
                finishedAt: null,
                deliveries: [{ recipientId: 'r1', status: 'skipped', reason: 'no_access' }],
              },
            ],
          }),
      }),
    )
    await renderApp('/schedules')
    await user.click(await screen.findByRole('button', { name: 'Recent runs of Weekly sales' }))
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByText('no_access')).toBeInTheDocument()
    expect(within(dialog).getByText('boss@example.com')).toBeInTheDocument()
    expect(await axeViolations(dialog)).toEqual([])
  })

  it('creates a report and surfaces 422 details', async () => {
    const user = userEvent.setup()
    let attempt = 0
    const fetchMock = mockApi(
      handlers({
        'POST /api/v1/subscriptions': () => {
          attempt++
          return attempt === 1
            ? problemResponse(422, 'Invalid schedule', {
                detail: 'Runs must be at least 5 minutes apart.',
              })
            : jsonResponse(subscription, 201)
        },
      }),
    )
    await renderApp('/schedules')
    await user.click(await screen.findByRole('button', { name: 'New report' }))
    const dialog = await screen.findByRole('dialog')
    expect(await axeViolations(dialog)).toEqual([])
    await user.type(within(dialog).getByLabelText('Name'), 'Daily')
    await user.selectOptions(within(dialog).getByLabelText('Target'), 'question')
    await within(dialog).findByRole('option', { name: 'Sales by week' })
    await user.selectOptions(within(dialog).getByLabelText('Saved question'), questionId)
    await user.selectOptions(within(dialog).getByLabelText('Schedule'), 'custom')
    await user.selectOptions(within(dialog).getByLabelText('Repeat'), 'cron')
    await user.clear(within(dialog).getByLabelText('Cron expression'))
    await user.type(within(dialog).getByLabelText('Cron expression'), '* * * * *')
    // Several pasted addresses are added at once.
    await user.click(within(dialog).getByLabelText('Email address'))
    await user.paste('a@example.com, B <b@example.com>')
    // send-as-owner is offered to administrators when the server allows it.
    expect(within(dialog).getByLabelText('Send as owner')).toBeInTheDocument()
    expect(
      within(dialog).getByText(/without an account in Kpivia will receive data/),
    ).toBeInTheDocument()

    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'Invalid schedule: Runs must be at least 5 minutes apart.',
    )
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })
    const sent = (await bodies(fetchMock, 'POST', '/api/v1/subscriptions')[1]?.json()) as Record<
      string,
      unknown
    >
    expect(sent).toMatchObject({
      name: 'Daily',
      targetId: questionId,
      cron: '* * * * *',
      format: 'none',
      // Yourself is filled in already; others are added to it.
      recipients: [
        { kind: 'email', email: testUser.email },
        { kind: 'email', email: 'a@example.com' },
        { kind: 'email', email: 'b@example.com' },
      ],
    })
    expect(typeof sent.timezone).toBe('string')
  })

  it('schedules a paginated report as a PDF attachment', async () => {
    const user = userEvent.setup()
    const reportId = '0198d000-0000-7000-8000-0000000000aa'
    const fetchMock = mockApi(
      handlers({
        'GET /api/v1/collections': () => jsonResponse({ items: [] }),
        'GET /api/v1/content': () =>
          jsonResponse({
            items: [{ id: reportId, kind: 'report', name: 'Invoice list', collectionId: null }],
          }),
        'POST /api/v1/subscriptions': () => jsonResponse(subscription, 201),
      }),
    )
    await renderApp('/schedules')
    await user.click(await screen.findByRole('button', { name: 'New report' }))
    const dialog = await screen.findByRole('dialog')
    await user.selectOptions(within(dialog).getByLabelText('Target'), 'report')
    await within(dialog).findByRole('option', { name: 'Invoice list' })
    await user.selectOptions(within(dialog).getByLabelText('Paginated report'), reportId)
    await user.selectOptions(within(dialog).getByLabelText('Attachment format'), 'pdf')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(bodies(fetchMock, 'POST', '/api/v1/subscriptions')).toHaveLength(1)
    })
    const sent = (await bodies(fetchMock, 'POST', '/api/v1/subscriptions')[0]?.json()) as Record<
      string,
      unknown
    >
    // Only the report and format were chosen: the rest is filled in.
    expect(sent).toMatchObject({
      name: 'Invoice list',
      targetKind: 'report',
      targetId: reportId,
      format: 'pdf',
      recipients: [{ kind: 'email', email: testUser.email }],
    })
  })

  it('hides send-as-owner for non-admins and email when it is disabled', async () => {
    const user = userEvent.setup()
    mockApi(
      handlers(
        {
          'GET /api/v1/schedule/settings': () => jsonResponse({ ...settings, emailEnabled: false }),
        },
        { admin: false },
      ),
    )
    await renderApp('/schedules')
    expect(screen.queryByRole('tab', { name: 'Channels' })).not.toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: 'Refresh jobs' })).not.toBeInTheDocument()
    await user.click(await screen.findByRole('button', { name: 'New report' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).queryByLabelText('Send as owner')).not.toBeInTheDocument()
    // No users list and no email: only the channel can be chosen.
    await user.type(within(dialog).getByLabelText('Email address'), 'a@example.com{Enter}')
    expect(within(dialog).getByRole('alert')).toHaveTextContent('No account has this address')
    expect(
      within(within(dialog).getByLabelText('Channel'))
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toHaveLength(2)
  })

  it('schedules a document as a PDF unless told otherwise', async () => {
    const user = userEvent.setup()
    const documentId = '0198d000-0000-7000-8000-0000000000dd'
    const fetchMock = mockApi(
      handlers({
        'GET /api/v1/collections': () => jsonResponse({ items: [] }),
        'GET /api/v1/content': () =>
          jsonResponse({
            items: [{ id: documentId, kind: 'document', name: 'Sales', collectionId: null }],
          }),
        'POST /api/v1/subscriptions': () => jsonResponse(subscription, 201),
      }),
    )
    await renderApp('/schedules')
    await user.click(await screen.findByRole('button', { name: 'New report' }))
    const dialog = await screen.findByRole('dialog')
    await within(dialog).findByRole('option', { name: 'Sales' })
    await user.selectOptions(within(dialog).getByLabelText('Document'), documentId)
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(bodies(fetchMock, 'POST', '/api/v1/subscriptions')).toHaveLength(1)
    })
    const sent = (await bodies(fetchMock, 'POST', '/api/v1/subscriptions')[0]?.json()) as Record<
      string,
      unknown
    >
    expect(sent).toMatchObject({
      name: 'Sales',
      targetKind: 'document',
      targetId: documentId,
      format: 'pdf',
    })
  })

  it('watches a column of a table in a document', async () => {
    const user = userEvent.setup()
    const documentId = '0198d000-0000-7000-8000-0000000000dd'
    const summary = { id: documentId, kind: 'document', name: 'Sales', collectionId: null }
    const block = {
      id: 'b1',
      type: 'table',
      kind: 'vertical',
      queryId: 'q1',
      assignment: { columns: ['orders.status', 'orders.amount'] },
      x: 0,
      y: 0,
      w: 6,
      h: 4,
    }
    const fetchMock = mockApi(
      handlers({
        'GET /api/v1/collections': () => jsonResponse({ items: [] }),
        'GET /api/v1/content': () => jsonResponse({ items: [summary] }),
        [`GET /api/v1/documents/${documentId}`]: () =>
          jsonResponse({
            ...summary,
            definition: {
              schemaVersion: 1,
              queries: [],
              reports: [{ id: 'r1', name: 'Report 1', layout: 'canvas', blocks: [block] }],
            },
          }),
        'POST /api/v1/alerts': () => jsonResponse({ name: 'Sales' }, 201),
      }),
    )
    await renderApp('/schedules')
    await user.click(await screen.findByRole('tab', { name: 'Alerts' }))
    await user.click(await screen.findByRole('button', { name: 'New alert' }))
    const dialog = await screen.findByRole('dialog')
    await within(dialog).findByRole('option', { name: 'Sales' })
    await user.selectOptions(within(dialog).getByLabelText('Document'), documentId)
    await within(dialog).findByRole('option', { name: 'Report 1: orders.status, orders.amount' })
    await user.selectOptions(within(dialog).getByLabelText('Table or chart'), 'b1')
    expect(within(dialog).getByLabelText('Column')).toHaveValue('orders.amount')
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(bodies(fetchMock, 'POST', '/api/v1/alerts')).toHaveLength(1)
    })
    const sent = (await bodies(fetchMock, 'POST', '/api/v1/alerts')[0]?.json()) as Record<
      string,
      unknown
    >
    expect(sent).toMatchObject({
      name: 'Sales',
      targetKind: 'document',
      targetId: documentId,
      targetBlock: 'b1',
      condition: { column: 'orders.amount', aggregate: 'sum' },
    })
  })

  it('builds a custom schedule with several times', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi(
      handlers({ 'POST /api/v1/subscriptions': () => jsonResponse(subscription, 201) }),
    )
    await renderApp('/schedules')
    await user.click(await screen.findByRole('button', { name: 'New report' }))
    const dialog = await screen.findByRole('dialog')
    await user.selectOptions(within(dialog).getByLabelText('Target'), 'question')
    await within(dialog).findByRole('option', { name: 'Sales by week' })
    await user.selectOptions(within(dialog).getByLabelText('Saved question'), questionId)
    await user.selectOptions(within(dialog).getByLabelText('Schedule'), 'custom')
    await user.click(within(dialog).getByRole('button', { name: 'Thu' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add time' }))
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(bodies(fetchMock, 'POST', '/api/v1/subscriptions')).toHaveLength(1)
    })
    const sent = (await bodies(fetchMock, 'POST', '/api/v1/subscriptions')[0]?.json()) as Record<
      string,
      unknown
    >
    expect(sent).toMatchObject({
      rule: { repeat: 'weekly', every: 1, weekdays: [1, 4], times: ['08:00', '12:00'] },
    })
    expect(sent).not.toHaveProperty('cron')
  })

  it('shows alert state, snoozes and evaluates', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi(
      handlers({
        [`PUT /api/v1/alerts/${alert.id}/snooze`]: () => jsonResponse(alert),
        [`POST /api/v1/alerts/${alert.id}/evaluate`]: () => new Response(null, { status: 202 }),
      }),
    )
    const { container } = await renderApp('/schedules')
    await user.click(await screen.findByRole('tab', { name: 'Alerts' }))
    expect(await screen.findByText('Low stock')).toBeInTheDocument()
    expect(screen.getByText('Firing')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    await user.selectOptions(screen.getByLabelText('Snooze Low stock'), '1d')
    await waitFor(() => {
      expect(bodies(fetchMock, 'PUT', `/api/v1/alerts/${alert.id}/snooze`)).toHaveLength(1)
    })
    const body = (await bodies(
      fetchMock,
      'PUT',
      `/api/v1/alerts/${alert.id}/snooze`,
    )[0]?.json()) as {
      until: string
    }
    expect(Date.parse(body.until) - Date.now()).toBeGreaterThan(23 * 3_600_000)

    await user.click(screen.getByRole('button', { name: 'Evaluate Low stock now' }))
    await waitFor(() => {
      expect(bodies(fetchMock, 'POST', `/api/v1/alerts/${alert.id}/evaluate`)).toHaveLength(1)
    })
  })

  it('builds alert conditions for each kind', async () => {
    const user = userEvent.setup()
    mockApi(handlers())
    await renderApp('/schedules')
    await user.click(await screen.findByRole('tab', { name: 'Alerts' }))
    await user.click(await screen.findByRole('button', { name: 'New alert' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByLabelText('Operator')).toBeInTheDocument()
    await user.selectOptions(within(dialog).getByLabelText('Condition type'), 'change')
    expect(within(dialog).getByLabelText('Direction')).toBeInTheDocument()
    expect(within(dialog).queryByLabelText('Operator')).not.toBeInTheDocument()
    await user.selectOptions(within(dialog).getByLabelText('Condition type'), 'anomaly')
    expect(within(dialog).getByLabelText('Time column')).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Sensitivity')).toHaveValue('medium')
    expect(within(dialog).queryByLabelText('Aggregate')).not.toBeInTheDocument()
    await user.selectOptions(within(dialog).getByLabelText('Condition type'), 'missing')
    expect(within(dialog).queryByLabelText('Column')).not.toBeInTheDocument()
    expect(await axeViolations(dialog)).toEqual([])
  })

  it('keeps channel secrets write-only', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi(
      handlers({
        [`PUT /api/v1/delivery-channels/${channelId}`]: () => jsonResponse(channel),
      }),
    )
    await renderApp('/schedules')
    await user.click(await screen.findByRole('tab', { name: 'Channels' }))
    await user.click(await screen.findByRole('button', { name: 'Edit Ops Slack' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByLabelText('Endpoint URL')).toHaveValue('')
    expect(await axeViolations(dialog)).toEqual([])
    await user.clear(within(dialog).getByLabelText('Name'))
    await user.type(within(dialog).getByLabelText('Name'), 'Renamed')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(bodies(fetchMock, 'PUT', `/api/v1/delivery-channels/${channelId}`)).toHaveLength(1)
    })
    const sent = (await bodies(
      fetchMock,
      'PUT',
      `/api/v1/delivery-channels/${channelId}`,
    )[0]?.json()) as Record<string, unknown>
    expect(sent).toEqual({ name: 'Renamed', kind: 'slack' })
  })

  it('lists refresh jobs and offers both job kinds', async () => {
    const user = userEvent.setup()
    mockApi(handlers())
    await renderApp('/schedules')
    await user.click(await screen.findByRole('tab', { name: 'Refresh jobs' }))
    expect(await screen.findByText('Warm sales')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'New refresh job' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByLabelText('Cache lifetime (minutes)')).toBeInTheDocument()
    await user.selectOptions(within(dialog).getByLabelText('Type'), 'materialise')
    expect(within(dialog).getByLabelText('Destination table')).toBeInTheDocument()
    expect(await axeViolations(dialog)).toEqual([])
  })
})
