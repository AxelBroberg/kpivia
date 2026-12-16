// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { Extract } from '@/api/extracts'
import { formatBytes } from '@/api/extracts'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const dsId = '01936b2e-0000-7000-8000-0000000000a1'
const source = {
  id: dsId,
  name: 'Warehouse',
  description: '',
  kind: 'postgres',
  host: 'db.internal',
  port: 5432,
  database: 'shop',
  username: 'bi',
  hasPassword: true,
  tlsMode: 'verify-full',
  tlsServerName: '',
  tlsCaCert: '',
  tlsClientCert: '',
  hasTlsClientKey: false,
  options: {},
  secretOptions: [],
  limits: {},
  version: 1,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-02T00:00:00Z',
}

const orders: Extract = {
  id: '01936b2e-0000-7000-8000-0000000000e1',
  name: 'Orders copy',
  dataSourceId: dsId,
  sourceKind: 'table',
  sourceSchema: 'public',
  sourceTable: 'orders',
  strategy: 'full',
  cron: '0 * * * *',
  timezone: 'Europe/Stockholm',
  maxStalenessSeconds: 3600,
  maxRows: 0,
  maxBytes: 0,
  idleRetentionDays: 0,
  enabled: true,
  version: 4,
  status: 'idle',
  lastError: '',
  progressRows: 0,
  consecutiveFailures: 0,
  cancelRequested: false,
  storedBytes: 1572864,
  serving: {
    generationId: '01936b2e-0000-7000-8000-0000000000f1',
    sizeBytes: 1572864,
    rowCount: 1200,
    refreshedAt: '2026-12-15T10:00:00Z',
  },
  lastRefreshAt: '2026-12-15T10:00:00Z',
  nextRefreshAt: '2026-12-15T11:00:00Z',
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-15T10:00:00Z',
}

const failing: Extract = {
  ...orders,
  id: '01936b2e-0000-7000-8000-0000000000e2',
  name: 'Broken copy',
  status: 'failed',
  lastError: 'connection refused',
  consecutiveFailures: 3,
  serving: undefined,
  storedBytes: 0,
}

const enabled = { enabled: true, encryption: 'volume', quotaBytes: 10737418240, usedBytes: 1572864 }

function handlers(extra: Parameters<typeof mockApi>[0] = {}) {
  return {
    'GET /api/v1/extracts': () => jsonResponse({ items: [orders, failing] }),
    'GET /api/v1/extracts/settings': () => jsonResponse(enabled),
    'GET /api/v1/datasources': () => jsonResponse({ items: [source] }),
    'GET /api/v1/semantic/models': () => jsonResponse([]),
    ...extra,
  }
}

describe('extracts list', () => {
  it('renders extracts, status, quota and has no axe violations', async () => {
    mockApi(handlers())
    const { container } = await renderApp('/extracts')
    expect(await screen.findByText('Orders copy')).toBeVisible()
    expect(screen.getAllByText('public.orders')[0]).toBeVisible()
    expect(screen.getByText('Idle')).toBeVisible()
    expect(screen.getByText('Failed')).toBeVisible()
    expect(screen.getByText('connection refused')).toBeVisible()
    expect(screen.getByText('Never refreshed')).toBeVisible()
    expect(screen.getByText(/Data as of/)).toBeVisible()
    expect(screen.getByText(/1,200 rows/)).toBeVisible()
    expect(screen.getByText(/Using 1.5 MB of 10 GB/)).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('disables creation and refresh when storage is not configured', async () => {
    mockApi(
      handlers({
        'GET /api/v1/extracts/settings': () =>
          jsonResponse({ ...enabled, enabled: false, quotaBytes: 0, usedBytes: 0 }),
      }),
    )
    await renderApp('/extracts')
    expect(await screen.findByText(/Extract storage is not configured/)).toBeVisible()
    expect(screen.getByRole('button', { name: 'New extract' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Refresh Orders copy now' })).toBeDisabled()
  })

  it('explains a missing read permission', async () => {
    mockApi(handlers({ 'GET /api/v1/extracts': () => problemResponse(403, 'Forbidden') }))
    await renderApp('/extracts')
    expect(await screen.findByText(/extracts.read permission/)).toBeVisible()
    expect(screen.queryByRole('button', { name: 'New extract' })).toBeNull()
  })

  it('hides manage actions once the server denies them', async () => {
    mockApi(
      handlers({
        [`POST /api/v1/extracts/${orders.id}/refresh`]: () => problemResponse(403, 'Forbidden'),
      }),
    )
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Refresh Orders copy now' }))
    await waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Refresh Orders copy now' })).toBeNull()
    })
    expect(screen.queryByRole('button', { name: 'New extract' })).toBeNull()
    expect(screen.getByText('Orders copy')).toBeVisible()
  })

  it('shows a friendly message when a refresh is already queued', async () => {
    mockApi(
      handlers({
        [`POST /api/v1/extracts/${orders.id}/refresh`]: () => problemResponse(409, 'Conflict'),
      }),
    )
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Refresh Orders copy now' }))
    expect(await screen.findByText('A refresh is already queued or running.')).toBeVisible()
  })

  it('creates a table extract with UI units converted', async () => {
    let body: Record<string, unknown> = {}
    mockApi(
      handlers({
        'POST /api/v1/extracts': async (req) => {
          body = (await req.json()) as Record<string, unknown>
          return jsonResponse({ ...orders, name: 'New one' }, 201)
        },
      }),
    )
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'New extract' }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText('Name'), 'New one')
    await user.selectOptions(within(dialog).getByLabelText('Data source'), dsId)
    await user.type(within(dialog).getByLabelText('Table'), 'orders')
    await user.clear(within(dialog).getByLabelText('Maximum staleness (minutes)'))
    await user.type(within(dialog).getByLabelText('Maximum staleness (minutes)'), '30')
    await user.type(within(dialog).getByLabelText('Maximum size (MB)'), '2')
    await user.click(within(dialog).getByRole('button', { name: 'Create extract' }))
    await waitFor(() => {
      expect(body).toMatchObject({
        name: 'New one',
        sourceKind: 'table',
        dataSourceId: dsId,
        sourceTable: 'orders',
        strategy: 'full',
        maxStalenessSeconds: 1800,
        maxBytes: 2 * 1024 * 1024,
        enabled: true,
      })
    })
    expect(body).not.toHaveProperty('version')
  })

  it('validates before sending', async () => {
    mockApi(handlers())
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'New extract' }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: 'Create extract' }))
    expect(await within(dialog).findByText('Enter a name.')).toBeVisible()
  })

  it('sends the edited version and explains a stale one', async () => {
    let body: Record<string, unknown> = {}
    mockApi(
      handlers({
        [`PUT /api/v1/extracts/${orders.id}`]: async (req) => {
          body = (await req.json()) as Record<string, unknown>
          return problemResponse(409, 'Conflict')
        },
      }),
    )
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit Orders copy' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByLabelText('Maximum staleness (minutes)')).toHaveValue(60)
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }))
    expect(await within(dialog).findByText(/Someone else changed this extract/)).toBeVisible()
    expect(body.version).toBe(4)
  })

  it('shows the server message on 422', async () => {
    mockApi(
      handlers({
        [`PUT /api/v1/extracts/${orders.id}`]: () =>
          problemResponse(422, 'Unprocessable', { detail: 'cron has 4 fields' }),
      }),
    )
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit Orders copy' }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }))
    expect(await within(dialog).findByText(/cron has 4 fields/)).toBeVisible()
  })

  it('shows progress while refreshing and cancels the refresh', async () => {
    let cancelled = false
    const running = { ...orders, status: 'refreshing' as const, progressRows: 12345 }
    mockApi(
      handlers({
        'GET /api/v1/extracts': () => jsonResponse({ items: [running] }),
        [`POST /api/v1/extracts/${orders.id}/cancel`]: () => {
          cancelled = true
          return jsonResponse({ ...running, cancelRequested: true }, 202)
        },
      }),
    )
    await renderApp('/extracts')
    expect(await screen.findByText('Loading... 12,345 rows')).toBeVisible()
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Cancel refresh of Orders copy' }))
    await waitFor(() => {
      expect(cancelled).toBe(true)
    })
  })

  it('shows Cancelling when a cancel is already requested', async () => {
    const running = { ...orders, status: 'refreshing' as const, cancelRequested: true }
    mockApi(handlers({ 'GET /api/v1/extracts': () => jsonResponse({ items: [running] }) }))
    await renderApp('/extracts')
    const button = await screen.findByRole('button', { name: 'Cancel refresh of Orders copy' })
    expect(button).toBeDisabled()
    expect(button).toHaveTextContent('Cancelling...')
  })

  it('explains when no refresh is running to cancel', async () => {
    const running = { ...orders, status: 'refreshing' as const }
    mockApi(
      handlers({
        'GET /api/v1/extracts': () => jsonResponse({ items: [running] }),
        [`POST /api/v1/extracts/${orders.id}/cancel`]: () => problemResponse(409, 'Conflict'),
      }),
    )
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Cancel refresh of Orders copy' }))
    expect(await screen.findByText('No refresh is running.')).toBeVisible()
  })

  it('shows repeated failures only after more than one', async () => {
    mockApi(handlers())
    await renderApp('/extracts')
    expect(
      await screen.findByText('Failed 3 times in a row; retrying with a growing delay'),
    ).toBeVisible()
  })

  it('confirms before deleting', async () => {
    let deleted = false
    mockApi(
      handlers({
        [`DELETE /api/v1/extracts/${orders.id}`]: () => {
          deleted = true
          return new Response(null, { status: 204 })
        },
      }),
    )
    await renderApp('/extracts')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Delete Orders copy' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/stored generations are destroyed/)).toBeVisible()
    expect(deleted).toBe(false)
    await user.click(within(dialog).getByRole('button', { name: 'Delete extract' }))
    await waitFor(() => {
      expect(deleted).toBe(true)
    })
  })
})

describe('data source extract mode', () => {
  const modeUrl = `/api/v1/extract-modes/data_source/${dsId}`
  const base = {
    [`GET /api/v1/datasources/${dsId}`]: () => jsonResponse(source),
    [`GET /api/v1/datasources/${dsId}/catalog`]: () => jsonResponse({ tables: [] }),
    'GET /api/v1/datasource-kinds': () =>
      jsonResponse({
        items: [
          {
            kind: 'postgres',
            displayName: 'PostgreSQL',
            dialect: 'postgres',
            defaultPort: 5432,
            capabilities: {
              network: true,
              tls: true,
              sshTunnel: true,
              readOnly: true,
              cancel: true,
              schemas: true,
              foreignKeys: true,
            },
            options: [],
          },
        ],
      }),
  }

  it('lets the user change the mode', async () => {
    let body: Record<string, unknown> = {}
    mockApi({
      ...base,
      [`GET ${modeUrl}`]: () =>
        jsonResponse({ scopeKind: 'data_source', scopeId: dsId, mode: 'live' }),
      [`PUT ${modeUrl}`]: async (req) => {
        body = (await req.json()) as Record<string, unknown>
        return jsonResponse({ scopeKind: 'data_source', scopeId: dsId, mode: 'auto' })
      },
    })
    await renderApp(`/data-sources/${dsId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('tab', { name: 'Settings' }))
    const select = await screen.findByLabelText('Extract mode')
    await user.selectOptions(select, 'auto')
    await waitFor(() => {
      expect(body).toEqual({ mode: 'auto' })
    })
    expect(await screen.findByText('Extract mode saved.')).toBeVisible()
  })

  it('is hidden without extracts.read', async () => {
    mockApi({ ...base, [`GET ${modeUrl}`]: () => problemResponse(403, 'Forbidden') })
    await renderApp(`/data-sources/${dsId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('tab', { name: 'Settings' }))
    await screen.findByLabelText('Name')
    expect(screen.queryByLabelText('Extract mode')).toBeNull()
  })
})

describe('formatBytes', () => {
  it('formats sizes', () => {
    expect(formatBytes(0, 'en')).toBe('0 B')
    expect(formatBytes(1536, 'en')).toBe('1.5 KB')
    expect(formatBytes(10 * 1024 ** 3, 'en')).toBe('10 GB')
  })
})
