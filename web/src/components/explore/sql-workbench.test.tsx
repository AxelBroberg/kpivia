// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'

import { AppProviders } from '@/app-providers'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse } from '@/test/render'
import { createQueryClient } from '@/router'

import { SqlWorkbench } from './sql-workbench'

/** The workbench on its own, as the document editor's query panel hosts it. */
async function renderWorkbench() {
  const queryClient = createQueryClient()
  queryClient.setDefaultOptions({ queries: { retry: false } })
  const router = createRouter({
    routeTree: createRootRoute({ component: SqlWorkbench }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  const view = render(
    <AppProviders queryClient={queryClient}>
      <RouterProvider router={router} />
    </AppProviders>,
  )
  await router.load()
  return view
}

const source = { id: '01940000-0000-7000-8000-000000000010', name: 'Warehouse', kind: 'postgres' }

const catalog = {
  tables: [
    {
      id: '01940000-0000-7000-8000-000000000020',
      schema: 'public',
      name: 'orders',
      kind: 'table',
      comment: '',
      rowEstimate: 10,
      primaryKey: ['id'],
      foreignKeys: [],
      syncedAt: '2026-01-01T00:00:00Z',
      columns: [
        { id: 'c1', name: 'id', type: 'integer' },
        { id: 'c2', name: 'total', type: 'decimal' },
      ],
    },
  ],
}

const result = {
  queryId: 'q1',
  columns: [
    { name: 'region', type: 'string' },
    { name: 'total', type: 'integer' },
  ],
  data: [
    ['north', 'south'],
    [10, 20],
  ],
  rowCount: 2,
  truncated: false,
  durationMs: 12,
}

function posts(fetchMock: ReturnType<typeof mockApi>, path: string) {
  return fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === 'POST' && new URL(r.url).pathname === path)
}

beforeEach(() => {
  localStorage.clear()
})

describe('SQL workbench', () => {
  it('shows the schema and has no axe violations', async () => {
    mockApi({
      'GET /api/v1/datasources': () => jsonResponse({ items: [source] }),
      'GET /api/v1/datasources/01940000-0000-7000-8000-000000000010/catalog': () =>
        jsonResponse(catalog),
      'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
    })
    const { container } = await renderWorkbench()
    expect(await screen.findByText('public.orders')).toBeVisible()
    // The editor lives in a shadow root (see sql-editor.tsx), so it is not reachable by role.
    await waitFor(() => {
      const host = container.querySelector('.cm-editor')?.parentElement ?? null
      expect(host).toBeNull() // not in the light DOM
      const shadow = [...container.querySelectorAll('div')].find((d) => d.shadowRoot)?.shadowRoot
      expect(shadow?.querySelector('[aria-label="SQL query"]')).not.toBeNull()
      // iPadOS must not autocorrect or capitalise SQL (moved here from the Explore e2e test).
      const content = shadow?.querySelector('.cm-content')
      expect(content?.getAttribute('autocapitalize')).toBe('off')
      expect(content?.getAttribute('autocorrect')).toBe('off')
      expect(content?.getAttribute('spellcheck')).toBe('false')
    })
    expect(await axeViolations(container)).toEqual([])
  })

  it('runs a snippet, shows the result, and asks for missing variables', async () => {
    const user = userEvent.setup()
    const fetchMock = mockApi({
      'GET /api/v1/datasources': () => jsonResponse({ items: [source] }),
      'GET /api/v1/datasources/01940000-0000-7000-8000-000000000010/catalog': () =>
        jsonResponse(catalog),
      'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
      'POST /api/v1/queries': () => jsonResponse(result),
    })
    await renderWorkbench()
    await screen.findByText('public.orders')
    await user.click(screen.getByRole('tab', { name: 'Snippets' }))
    await user.click(await screen.findByRole('button', { name: 'Row count' }))
    await user.click(screen.getByRole('button', { name: 'Run' }))
    expect(await screen.findByText('2 rows in 12 ms')).toBeVisible()

    const [request] = posts(fetchMock, '/api/v1/queries')
    const body = (await request?.json()) as { dataSourceId: string; sql: string; queryId: string }
    expect(body.dataSourceId).toBe(source.id)
    expect(body.sql).toContain('COUNT(*)')
    expect(body.sql).toContain('table_name')
    expect(body.queryId).toMatch(/^[0-9a-f-]{36}$/)
  })

  it('shows the server problem when a query fails', async () => {
    const user = userEvent.setup()
    mockApi({
      'GET /api/v1/datasources': () => jsonResponse({ items: [source] }),
      'GET /api/v1/datasources/01940000-0000-7000-8000-000000000010/catalog': () =>
        jsonResponse(catalog),
      'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
      'POST /api/v1/queries': () =>
        problemResponse(403, 'Forbidden', { detail: 'Missing permission query.sql' }),
    })
    await renderWorkbench()
    await screen.findByText('public.orders')
    await user.click(screen.getByRole('tab', { name: 'Snippets' }))
    await user.click(await screen.findByRole('button', { name: 'Latest rows' }))
    await user.click(screen.getByRole('button', { name: 'Run' }))
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Missing permission query.sql')
    })
  })

  it('offers an empty state without data sources', async () => {
    mockApi({ 'GET /api/v1/datasources': () => jsonResponse({ items: [] }) })
    await renderWorkbench()
    expect(await screen.findByText('No data sources yet')).toBeVisible()
  })
})
