// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import type { GridQuery } from '@/grid/contract'
import type { components } from './schema.gen'
import { api, unwrap } from './client'

export type Analysis = components['schemas']['Analysis']
export type AnalysisItem = components['schemas']['ContentItem']

/** Saved analyses the caller can open (root items are the caller's own). */
export const analysesQueryOptions = queryOptions({
  queryKey: ['content', 'analyses'],
  queryFn: async ({ signal }) =>
    unwrap(await api.GET('/api/v1/content', { params: { query: { kind: 'analysis' } }, signal }))
      .items,
})

export async function getAnalysis(analysisId: string, signal?: AbortSignal) {
  return unwrap(
    await api.GET('/api/v1/analyses/{analysisId}', { params: { path: { analysisId } }, signal }),
  )
}

/** Stores the steps, never results; opening it runs them with the viewer's own permissions. */
export async function saveAnalysis(input: {
  id?: string
  version?: number
  name: string
  query: GridQuery
}) {
  const definition = { schemaVersion: 1 as const, query: input.query }
  if (input.id && input.version !== undefined) {
    return unwrap(
      await api.PUT('/api/v1/analyses/{analysisId}', {
        params: { path: { analysisId: input.id } },
        body: { version: input.version, name: input.name, definition },
      }),
    )
  }
  return unwrap(await api.POST('/api/v1/analyses', { body: { name: input.name, definition } }))
}
