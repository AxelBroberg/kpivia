// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import type { components } from './schema.gen'
import { api, ApiError, unwrap } from './client'

export type Report = components['schemas']['Report']
export type ReportDefinition = components['schemas']['ReportDefinition']
export type ReportItem = components['schemas']['ContentItem']

/** Reports the caller can open: the root and every visible collection. */
export const reportsQueryOptions = queryOptions({
  queryKey: ['content', 'report'],
  queryFn: async ({ signal }) => {
    const collections = unwrap(await api.GET('/api/v1/collections', { signal })).items
    const places: (string | undefined)[] = [undefined, ...collections.map((c) => c.id)]
    const lists = await Promise.all(
      places.map(async (collectionId) =>
        unwrap(
          await api.GET('/api/v1/content', {
            params: { query: { kind: 'report', collectionId } },
            signal,
          }),
        ).items.map((item) => item),
      ),
    )
    return lists.flat().sort((a, b) => a.name.localeCompare(b.name))
  },
})

export const reportQueryOptions = (reportId: string) =>
  queryOptions({
    queryKey: ['report', reportId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/reports/{reportId}', { params: { path: { reportId } }, signal }),
      ),
  })

export async function createReport(name: string, definition: ReportDefinition) {
  return unwrap(await api.POST('/api/v1/reports', { body: { name, definition } }))
}

/** Saves a new version; the server refuses (409) when the report changed since `version`. */
export async function saveReport(input: {
  id: string
  version: number
  name: string
  definition: ReportDefinition
}) {
  return unwrap(
    await api.PUT('/api/v1/reports/{reportId}', {
      params: { path: { reportId: input.id } },
      body: { version: input.version, name: input.name, definition: input.definition },
    }),
  )
}

export type ReportFileFormat = 'pdf' | 'csv' | 'xlsx'

const toParams = (params: Record<string, string>) =>
  Object.entries(params).map(([k, v]) => `${k}=${v}`)

/** Runs the report as the signed-in user and returns the file (PDF, or its rows as CSV or Excel). */
export async function renderReportFile(
  reportId: string,
  format: ReportFileFormat,
  params: Record<string, string> = {},
) {
  const path = `/api/v1/reports/{reportId}/${format}` as const
  const { data, error, response } = await api.GET(path, {
    params: { path: { reportId }, query: { param: toParams(params) } },
    parseAs: 'blob',
  })
  if (data === undefined || !response.ok) {
    const problem = error as { detail?: string; title?: string; status?: number } | undefined
    throw new ApiError(response.status, problem?.status ? (problem as never) : undefined)
  }
  return data
}

export const renderReportPdf = (reportId: string, params: Record<string, string> = {}) =>
  renderReportFile(reportId, 'pdf', params)

export type ReportPreview = components['schemas']['ReportPreview']

/** Lays out an unsaved design with the caller's real data (capped at 500 rows). */
export async function previewReport(input: {
  definition: ReportDefinition
  params?: Record<string, string>
}) {
  return unwrap(
    await api.POST('/api/v1/reports/preview', {
      body: { definition: input.definition, params: toParams(input.params ?? {}) },
    }),
  )
}
