// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, ApiError, expectOk, unwrap } from './client'
import type { components } from './schema.gen'

export type InputTable = components['schemas']['InputTable']
export type InputColumn = components['schemas']['InputColumn']
export type InputRow = components['schemas']['InputRow']
export type InputValues = Record<string, unknown>

/** Input tables the caller can see, with their level on each. */
export const inputTablesOptions = () =>
  queryOptions({
    queryKey: ['input-tables'],
    queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/input-tables', { signal })).items,
  })

export const inputTableOptions = (tableId: string) =>
  queryOptions({
    queryKey: ['input-table', tableId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/input-tables/{tableId}', {
          params: { path: { tableId } },
          signal,
        }),
      ),
    staleTime: 30_000,
  })

/**
 * Rows of a table. They are refetched every 30 seconds and when the window
 * regains focus, so edits others saved show up without a reload.
 */
export const inputRowsOptions = (tableId: string) =>
  queryOptions({
    queryKey: ['input-rows', tableId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/input-tables/{tableId}/rows', {
          params: { path: { tableId }, query: { limit: 500 } },
          signal,
        }),
      ).items,
    refetchInterval: 30_000,
  })

export async function createInputRow(tableId: string, values: InputValues): Promise<InputRow> {
  return unwrap(
    await api.POST('/api/v1/input-tables/{tableId}/rows', {
      params: { path: { tableId } },
      body: { values },
    }),
  )
}

export async function updateInputRow(
  tableId: string,
  rowId: string,
  values: InputValues,
  version: number,
): Promise<InputRow> {
  return unwrap(
    await api.PUT('/api/v1/input-tables/{tableId}/rows/{rowId}', {
      params: { path: { tableId, rowId } },
      body: { values, version },
    }),
  )
}

export async function deleteInputRow(
  tableId: string,
  rowId: string,
  version: number,
): Promise<void> {
  expectOk(
    await api.DELETE('/api/v1/input-tables/{tableId}/rows/{rowId}', {
      params: { path: { tableId, rowId }, query: { version } },
    }),
  )
}

export type InputPublication = components['schemas']['InputPublication']

/** Where a table is published to the semantic layer; null when it is not. */
export const inputPublicationOptions = (tableId: string) =>
  queryOptions({
    queryKey: ['input-table', tableId, 'publication'],
    queryFn: async ({ signal }): Promise<InputPublication | null> => {
      try {
        return unwrap(
          await api.GET('/api/v1/input-tables/{tableId}/publication', {
            params: { path: { tableId } },
            signal,
          }),
        )
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null
        throw e
      }
    },
    refetchInterval: 20_000,
  })

export async function publishInputTable(
  tableId: string,
  sourceId: string,
  table: string,
): Promise<InputPublication> {
  return unwrap(
    await api.PUT('/api/v1/input-tables/{tableId}/publication', {
      params: { path: { tableId } },
      body: { sourceId, table },
    }),
  )
}

export async function unpublishInputTable(tableId: string): Promise<void> {
  expectOk(
    await api.DELETE('/api/v1/input-tables/{tableId}/publication', {
      params: { path: { tableId } },
    }),
  )
}
