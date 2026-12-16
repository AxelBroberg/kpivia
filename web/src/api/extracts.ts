// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, expectOk, unwrap } from './client'
import type { components } from './schema.gen'

export type Extract = components['schemas']['Extract']
export type ExtractInput = components['schemas']['ExtractInput']
export type ExtractSettings = components['schemas']['ExtractSettings']
export type ExtractMode = components['schemas']['ExtractMode']['mode']

export const extractKeys = {
  all: ['extracts'] as const,
  list: () => [...extractKeys.all, 'list'] as const,
  settings: () => [...extractKeys.all, 'settings'] as const,
  mode: (dataSourceId: string) => [...extractKeys.all, 'mode', dataSourceId] as const,
}

export const EXTRACT_MODES = ['live', 'extract', 'auto'] as const satisfies readonly ExtractMode[]

/** Polls while an extract is queued or refreshing. */
export const extractsQueryOptions = queryOptions({
  queryKey: extractKeys.list(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/extracts', { signal })).items,
  refetchInterval: (query) =>
    query.state.data?.some((e) => e.status === 'queued' || e.status === 'refreshing')
      ? 3000
      : false,
})

export const extractSettingsQueryOptions = queryOptions({
  queryKey: extractKeys.settings(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/extracts/settings', { signal })),
})

export const extractModeQueryOptions = (dataSourceId: string) =>
  queryOptions({
    queryKey: extractKeys.mode(dataSourceId),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/extract-modes/{scopeKind}/{scopeId}', {
          params: { path: { scopeKind: 'data_source', scopeId: dataSourceId } },
          signal,
        }),
      ),
    retry: false,
  })

export async function setExtractMode(dataSourceId: string, mode: ExtractMode) {
  return unwrap(
    await api.PUT('/api/v1/extract-modes/{scopeKind}/{scopeId}', {
      params: { path: { scopeKind: 'data_source', scopeId: dataSourceId } },
      body: { mode },
    }),
  )
}

export async function createExtract(body: ExtractInput) {
  return unwrap(await api.POST('/api/v1/extracts', { body }))
}

export async function updateExtract(id: string, body: ExtractInput) {
  return unwrap(
    await api.PUT('/api/v1/extracts/{extractId}', {
      params: { path: { extractId: id } },
      body,
    }),
  )
}

export async function deleteExtract(id: string) {
  expectOk(
    await api.DELETE('/api/v1/extracts/{extractId}', { params: { path: { extractId: id } } }),
  )
}

export async function refreshExtract(id: string) {
  return unwrap(
    await api.POST('/api/v1/extracts/{extractId}/refresh', {
      params: { path: { extractId: id } },
    }),
  )
}

export async function cancelExtractRefresh(id: string) {
  return unwrap(
    await api.POST('/api/v1/extracts/{extractId}/cancel', {
      params: { path: { extractId: id } },
    }),
  )
}

export async function setExtractPaused(id: string, paused: boolean) {
  const params = { params: { path: { extractId: id } } }
  return unwrap(
    paused
      ? await api.POST('/api/v1/extracts/{extractId}/pause', params)
      : await api.POST('/api/v1/extracts/{extractId}/resume', params),
  )
}

/** Human readable size, e.g. "1.5 MB". */
export function formatBytes(bytes: number, language: string): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  const n = new Intl.NumberFormat(language, { maximumFractionDigits: i === 0 ? 0 : 1 }).format(
    value,
  )
  return `${n} ${units[i] ?? 'B'}`
}
