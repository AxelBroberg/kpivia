// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type DataSource = components['schemas']['DataSource']
export type DataSourceCatalog = components['schemas']['DataSourceCatalog']
export type CatalogTable = components['schemas']['CatalogTable']
export type QueryHistoryEntry = components['schemas']['QueryHistoryEntry']
export type QueryResult = components['schemas']['QueryResult']

export const dataSourcesQueryOptions = queryOptions({
  queryKey: ['datasources'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/datasources', { signal })).items,
})

export const catalogQueryOptions = (dataSourceId: string) =>
  queryOptions({
    queryKey: ['datasources', dataSourceId, 'catalog'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/datasources/{dataSourceId}/catalog', {
          params: { path: { dataSourceId } },
          signal,
        }),
      ),
    staleTime: 60 * 1000,
  })

export const queryHistoryKey = ['query-history'] as const

export const queryHistoryQueryOptions = (dataSourceId: string | undefined) =>
  queryOptions({
    queryKey: [...queryHistoryKey, dataSourceId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/query-history', {
          params: { query: { dataSourceId, limit: 30 } },
          signal,
        }),
      ).items,
  })

export interface RunSqlInput {
  dataSourceId: string
  sql: string
  queryId: string
  signal?: AbortSignal
}

/** Runs a read-only statement; the result is never cached across edits of the text. */
export async function runSql({ dataSourceId, sql, queryId, signal }: RunSqlInput) {
  const result = unwrap(
    await api.POST('/api/v1/queries', {
      body: { dataSourceId, sql, queryId, cache: 'use' },
      signal,
    }),
  )
  // The same operation can stream server-sent events; this call never asks for them.
  if (typeof result === 'string') throw new Error('Unexpected streamed response')
  return result
}

/** Asks the server to stop a running query at the source. Best effort. */
export async function cancelSql(queryId: string): Promise<void> {
  await api.POST('/api/v1/queries/{queryId}/cancel', { params: { path: { queryId } } })
}
