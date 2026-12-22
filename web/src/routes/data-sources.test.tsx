// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { ApiError } from '@/api/client'
import * as datasources from '@/api/datasources'

import { tableNameFor } from '@/lib/table-name'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const kinds = [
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
  {
    kind: 'uploads',
    displayName: 'Uploaded files',
    dialect: 'duckdb',
    defaultPort: 0,
    capabilities: {
      network: false,
      tls: false,
      sshTunnel: false,
      readOnly: false,
      cancel: true,
      schemas: true,
      foreignKeys: false,
    },
    options: [],
  },
]

const warehouse = {
  id: '01936b2e-0000-7000-8000-0000000000a1',
  name: 'Warehouse',
  description: 'Main database',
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
  version: 3,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-02T00:00:00Z',
}

const catalog = {
  sync: {
    status: 'succeeded',
    tableCount: 1,
    requestedAt: '2026-01-02T00:00:00Z',
    finishedAt: '2026-01-02T00:00:05Z',
  },
  tables: [
    {
      id: 't1',
      schema: 'public',
      name: 'orders',
      kind: 'table',
      comment: '',
      rowEstimate: 120,
      primaryKey: ['id'],
      foreignKeys: [],
      syncedAt: '2026-01-02T00:00:05Z',
      columns: [
        {
          id: 'c1',
          name: 'email',
          position: 1,
          databaseType: 'text',
          type: 'string',
          nullable: false,
          comment: '',
          semanticType: 'email',
          pii: true,
          inferredSemanticType: 'email',
          inferredPii: true,
          overridden: false,
        },
      ],
    },
  ],
}

describe('data sources list', () => {
  it('lists sources without secrets and has no axe violations', async () => {
    mockApi({
      'GET /api/v1/datasources': () => jsonResponse({ items: [warehouse] }),
      'GET /api/v1/datasource-kinds': () => jsonResponse({ items: kinds }),
    })
    const { container } = await renderApp('/data-sources')
    expect(await screen.findByRole('link', { name: 'Warehouse' })).toBeVisible()
    expect(screen.getByText('PostgreSQL')).toBeVisible()
    expect(screen.getByText('db.internal:5432 / shop')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('shows an empty state and explains a missing permission', async () => {
    mockApi({
      'GET /api/v1/datasources': () => jsonResponse({ items: [] }),
      'GET /api/v1/datasource-kinds': () => jsonResponse({ items: kinds }),
    })
    const { unmount } = await renderApp('/data-sources')
    expect(await screen.findByText('No data sources connected')).toBeVisible()
    unmount()

    mockApi({
      'GET /api/v1/datasources': () => problemResponse(403, 'Forbidden'),
      'GET /api/v1/datasource-kinds': () => problemResponse(403, 'Forbidden'),
    })
    await renderApp('/data-sources')
    expect(await screen.findByText(/datasources.read permission/)).toBeVisible()
  })

  it('adds a PostgreSQL source and sends the password only on create', async () => {
    let body: Record<string, unknown> = {}
    mockApi({
      'GET /api/v1/datasources': () => jsonResponse({ items: [] }),
      'GET /api/v1/datasource-kinds': () => jsonResponse({ items: kinds }),
      'POST /api/v1/datasources': async (req) => {
        body = (await req.json()) as Record<string, unknown>
        return jsonResponse(warehouse, 201)
      },
      [`GET /api/v1/datasources/${warehouse.id}`]: () => jsonResponse(warehouse),
      [`GET /api/v1/datasources/${warehouse.id}/catalog`]: () => jsonResponse({ tables: [] }),
    })
    await renderApp('/data-sources')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Add data source' }))
    await user.type(await screen.findByLabelText('Name'), 'Warehouse')
    await user.type(screen.getByLabelText('Host'), 'db.internal')
    await user.type(screen.getByLabelText('Username'), 'bi')
    await user.type(screen.getByLabelText('Password'), 'pa55-word-x')
    await user.click(screen.getByRole('button', { name: 'Add data source', hidden: false }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Warehouse' })).toBeVisible()
    expect(body).toMatchObject({
      name: 'Warehouse',
      kind: 'postgres',
      host: 'db.internal',
      username: 'bi',
      password: 'pa55-word-x',
      tlsMode: 'verify-full',
    })
  })
})

describe('data source page', () => {
  const handlers = {
    [`GET /api/v1/datasources/${warehouse.id}`]: () => jsonResponse(warehouse),
    [`GET /api/v1/datasources/${warehouse.id}/catalog`]: () => jsonResponse(catalog),
    'GET /api/v1/datasource-kinds': () => jsonResponse({ items: kinds }),
  }

  it('offers a report from any table', async () => {
    mockApi({
      ...handlers,
      'GET /api/v1/permissions/mine': () =>
        jsonResponse({ permissions: [{ key: 'models.manage' }, { key: 'content.create' }] }),
    })
    await renderApp(`/data-sources/${warehouse.id}`)
    expect(await screen.findByRole('link', { name: 'Create report from orders' })).toHaveAttribute(
      'href',
      '/documents/new?fromSource=Warehouse&table=orders&schema=public',
    )
  })

  it('names the source after its database and reads a pasted connection string', async () => {
    let body: Record<string, unknown> = {}
    mockApi({
      ...handlers,
      'GET /api/v1/datasources': () => jsonResponse({ items: [{ ...warehouse, name: 'Shop' }] }),
      'POST /api/v1/datasources': async (req) => {
        body = (await req.json()) as Record<string, unknown>
        return jsonResponse(warehouse, 201)
      },
    })
    await renderApp('/data-sources')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Add data source' }))
    await user.click(await screen.findByLabelText('Host'))
    await user.paste('postgres://bi:secret@db.internal:5433/shop?sslmode=require')
    await user.click(screen.getByRole('button', { name: 'Add data source', hidden: false }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Warehouse' })).toBeVisible()
    expect(body).toMatchObject({
      name: 'shop_2',
      host: 'db.internal',
      port: 5433,
      database: 'shop',
      username: 'bi',
      password: 'secret',
      tlsMode: 'require',
    })
  })

  it('browses the schema and has no axe violations', async () => {
    mockApi(handlers)
    const { container } = await renderApp(`/data-sources/${warehouse.id}`)
    expect(await screen.findByText('public.orders')).toBeVisible()
    expect(screen.getByText('Synced')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('never puts the stored password into the settings form, and keeps it on save', async () => {
    let body: Record<string, unknown> = {}
    mockApi({
      ...handlers,
      [`PUT /api/v1/datasources/${warehouse.id}`]: async (req) => {
        body = (await req.json()) as Record<string, unknown>
        return jsonResponse({ ...warehouse, version: 4 })
      },
    })
    await renderApp(`/data-sources/${warehouse.id}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('tab', { name: 'Settings' }))
    const password = await screen.findByLabelText('Password')
    expect(password).toHaveValue('')
    expect(password).toHaveAttribute('placeholder', 'Unchanged')
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByText('Settings saved.')).toBeVisible()
    expect(body.version).toBe(3)
    expect(body).not.toHaveProperty('password')
  })

  it('shows a test result', async () => {
    mockApi({
      ...handlers,
      [`POST /api/v1/datasources/${warehouse.id}/test`]: () =>
        jsonResponse({ ok: false, latencyMs: 5, error: 'password authentication failed' }),
    })
    await renderApp(`/data-sources/${warehouse.id}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('tab', { name: 'Settings' }))
    await user.click(await screen.findByRole('button', { name: 'Test connection' }))
    expect(await screen.findByText(/password authentication failed/)).toBeVisible()
  })

  it('shows not found', async () => {
    mockApi({
      ...handlers,
      [`GET /api/v1/datasources/${warehouse.id}`]: () => problemResponse(404, 'Not Found'),
    })
    await renderApp(`/data-sources/${warehouse.id}`)
    expect(await screen.findByText('Data source not found')).toBeVisible()
  })
})

describe('uploads source', () => {
  const files = {
    ...warehouse,
    kind: 'uploads',
    host: '',
    port: 0,
    database: 'uploads/x',
    username: '',
  }
  it('lists tables and uploads a file with fields before the file', async () => {
    const upload = vi
      .spyOn(datasources, 'uploadFile')
      .mockResolvedValue({ name: 'orders', rowCount: 2 } as datasources.UploadTable)
    mockApi({
      [`GET /api/v1/datasources/${files.id}`]: () => jsonResponse(files),
      [`GET /api/v1/datasources/${files.id}/catalog`]: () => jsonResponse({ tables: [] }),
      [`GET /api/v1/datasources/${files.id}/uploads`]: () =>
        jsonResponse({
          items: [
            {
              name: 'sales',
              fileName: 'sales.csv',
              format: 'csv',
              rowCount: 1200,
              createdBy: 'x',
              createdAt: '2026-01-01T00:00:00Z',
              updatedAt: '2026-01-01T00:00:00Z',
            },
          ],
        }),
      'GET /api/v1/datasource-kinds': () => jsonResponse({ items: kinds }),
    })
    const { container } = await renderApp(`/data-sources/${files.id}`)
    expect(await screen.findByRole('cell', { name: 'sales' })).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
    const user = userEvent.setup()
    await user.upload(
      screen.getByLabelText('File'),
      new File(['a,b\n1,2\n'], 'Orders 2026.csv', { type: 'text/csv' }),
    )
    expect(screen.getByLabelText('Table')).toHaveValue('orders_2026')
    await user.click(screen.getByRole('button', { name: 'Upload' }))
    expect(await screen.findByText('orders now has 2 rows.')).toBeVisible()
    expect(upload).toHaveBeenCalledWith(
      files.id,
      expect.objectContaining({ table: 'orders_2026', mode: 'create' }),
      expect.any(Function),
    )
  })

  it('explains a 413 that did not come from Kpivia', async () => {
    mockApi({
      [`GET /api/v1/datasources/${files.id}`]: () => jsonResponse(files),
      [`GET /api/v1/datasources/${files.id}/catalog`]: () => jsonResponse({ tables: [] }),
      [`GET /api/v1/datasources/${files.id}/uploads`]: () => jsonResponse({ items: [] }),
      'GET /api/v1/datasource-kinds': () => jsonResponse({ items: kinds }),
    })
    vi.spyOn(datasources, 'uploadFile').mockRejectedValue(new ApiError(413))
    await renderApp(`/data-sources/${files.id}`)
    const user = userEvent.setup()
    await user.upload(await screen.findByLabelText('File'), new File(['a\n1\n'], 'big.csv'))
    await user.click(screen.getByRole('button', { name: 'Upload' }))
    expect(await screen.findByText(/too large to send to this server/)).toBeVisible()
  })
})

describe('large files', () => {
  it('sends them in pieces, once for preview and load', async () => {
    const calls: string[] = []
    const base = '/api/v1/datasources/d1/uploads'
    mockApi({
      [`POST ${base}/pending`]: () => jsonResponse({ uploadId: 'u1' }, 201),
      [`PUT ${base}/pending/u1`]: () => {
        calls.push('piece')
        return jsonResponse({ received: 1 })
      },
      [`POST ${base}/preview`]: () => jsonResponse({ format: 'csv', columns: [], rows: [] }),
      [`POST ${base}`]: () => jsonResponse({ name: 'big', rowCount: 1 }, 201),
    })
    const file = new File(['a'], 'big.csv')
    Object.defineProperty(file, 'size', { value: datasources.PIECE_BYTES + 1 })
    // jsdom's Blob cannot be a request body in tests.
    Object.defineProperty(file, 'slice', { value: () => 'a' })
    const progress = vi.fn()
    await datasources.previewUpload('d1', file, progress)
    await datasources.uploadFile('d1', { table: 'big', mode: 'create', file })
    expect(calls).toHaveLength(2)
    expect(progress).toHaveBeenLastCalledWith(1)
  })
})

describe('upload form body', () => {
  it('puts the fields before the file', () => {
    const form = datasources.uploadForm({
      table: 'sales',
      mode: 'append',
      retentionDays: 7,
      file: new File(['x'], 'a.csv'),
    })
    expect([...form.keys()]).toEqual(['table', 'mode', 'retentionDays', 'file'])
  })
})

describe('tableNameFor', () => {
  it('derives a valid table name', () => {
    expect(tableNameFor('Sales 2026.csv')).toBe('sales_2026')
    expect(tableNameFor('2026 sales.xlsx')).toBe('t_2026_sales')
    expect(tableNameFor('.csv')).toBe('t_')
  })
})
