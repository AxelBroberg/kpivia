// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { jsonResponse, mockApi, renderApp } from '@/test/render'

import { starterQuery } from './from-table'

const columns = [
  { name: 'Region', type: 'string', databaseType: 'VARCHAR', pii: false, semanticType: '' },
  { name: 'Amount', type: 'decimal', databaseType: 'DOUBLE', pii: false, semanticType: '' },
]

describe('starterQuery', () => {
  it('sums measures by the first plain text dimension', () => {
    expect(
      starterQuery({
        name: 'sales',
        data_source: 'files',
        dimensions: [
          { name: 'year', type: 'integer' },
          { name: 'mail', type: 'string', pii: 'email' },
          { name: 'region', type: 'string' },
        ],
        measures: [
          { name: 'row_count', agg: 'count' },
          { name: 'amount', agg: 'sum', column: 'amount' },
        ],
      }),
    ).toEqual({
      kind: 'semantic',
      dimensions: [{ field: 'sales.region' }],
      measures: ['sales.amount'],
    })
  })
})

describe('new document from an uploaded table', () => {
  it('creates the model and the document in one go', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/semantic/models': () => jsonResponse([]),
      'GET /api/v1/datasources': () =>
        jsonResponse({ items: [{ id: 'ds1', name: 'Files', kind: 'uploads' }] }),
      'GET /api/v1/datasources/ds1/catalog': () =>
        jsonResponse({
          tables: [{ id: 't1', schema: 'main', name: 'sales', primaryKey: [], columns }],
        }),
      'POST /api/v1/semantic/models': () =>
        jsonResponse(
          {
            id: 'm1',
            model: {
              name: 'sales',
              data_source: 'Files',
              dimensions: [{ name: 'region', type: 'string' }],
              measures: [{ name: 'amount', agg: 'sum', column: 'Amount' }],
            },
          },
          201,
        ),
      'POST /api/v1/documents': () => jsonResponse({ id: 'd1' }, 201),
    })
    const { router } = await renderApp('/documents/new?fromSource=Files&table=sales')

    await waitFor(() => {
      expect(router.state.location.pathname).toBe('/documents/d1')
    })
    const posted = fetchMock.mock.calls
      .map(([input]) => input as Request)
      .find((r) => r.method === 'POST' && r.url.endsWith('/api/v1/documents'))
    expect(await posted?.text()).toContain('sales.amount')
  })

  it('says so when the report cannot be made', async () => {
    mockApi({ 'GET /api/v1/semantic/models': () => jsonResponse([]) })
    await renderApp('/documents/new?fromModel=missing')
    expect(await screen.findByRole('alert')).toHaveTextContent('could not be created')
  })
})
