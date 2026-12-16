// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type DataSource = components['schemas']['DataSource']
export type DataSourceInput = components['schemas']['DataSourceInput']
export type DataSourceKind = components['schemas']['DataSourceKind']
export type DataSourceCatalog = components['schemas']['DataSourceCatalog']
export type CatalogTable = components['schemas']['CatalogTable']
export type CatalogColumn = components['schemas']['CatalogColumn']
export type CatalogSync = components['schemas']['CatalogSync']
export type ConnectionTestResult = components['schemas']['ConnectionTestResult']
export type UploadTable = components['schemas']['UploadTable']
export type UploadPreview = components['schemas']['UploadPreview']
export type TLSMode = components['schemas']['TLSMode']

/** The connector kind whose tables come from uploaded files. */
export const UPLOADS_KIND = 'uploads'

export const dataSourceKeys = {
  all: ['datasources'] as const,
  list: () => [...dataSourceKeys.all, 'list'] as const,
  detail: (id: string) => [...dataSourceKeys.all, 'detail', id] as const,
  catalog: (id: string) => [...dataSourceKeys.all, 'catalog', id] as const,
  uploads: (id: string) => [...dataSourceKeys.all, 'uploads', id] as const,
}

export const dataSourceKindsQueryOptions = queryOptions({
  queryKey: ['datasource-kinds'],
  queryFn: async ({ signal }) =>
    unwrap(await api.GET('/api/v1/datasource-kinds', { signal })).items,
  staleTime: 10 * 60 * 1000,
})

export const dataSourcesQueryOptions = queryOptions({
  queryKey: dataSourceKeys.list(),
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/datasources', { signal })).items,
})

export function dataSourceQueryOptions(id: string) {
  return queryOptions({
    queryKey: dataSourceKeys.detail(id),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/datasources/{dataSourceId}', {
          params: { path: { dataSourceId: id } },
          signal,
        }),
      ),
  })
}

/** Polls while a schema sync is queued or running. */
export function catalogQueryOptions(id: string) {
  return queryOptions({
    queryKey: dataSourceKeys.catalog(id),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/datasources/{dataSourceId}/catalog', {
          params: { path: { dataSourceId: id } },
          signal,
        }),
      ),
    refetchInterval: (query) => {
      const status = query.state.data?.sync?.status
      return status === 'queued' || status === 'running' ? 2000 : false
    },
  })
}

export function uploadsQueryOptions(id: string) {
  return queryOptions({
    queryKey: dataSourceKeys.uploads(id),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/datasources/{dataSourceId}/uploads', {
          params: { path: { dataSourceId: id } },
          signal,
        }),
      ).items,
  })
}

export interface UploadRequest {
  table: string
  mode: 'create' | 'replace' | 'append'
  retentionDays?: number
  file: File
}

/** Builds the multipart body; the server needs the fields before the file. */
export function uploadForm(req: Partial<UploadRequest> & { file: File }): FormData {
  const form = new FormData()
  if (req.table) form.append('table', req.table)
  if (req.mode) form.append('mode', req.mode)
  if (req.retentionDays) form.append('retentionDays', String(req.retentionDays))
  form.append('file', req.file)
  return form
}

const passFormData = (body: unknown) => body as FormData

export async function uploadFile(id: string, req: UploadRequest): Promise<UploadTable> {
  return unwrap(
    await api.POST('/api/v1/datasources/{dataSourceId}/uploads', {
      params: { path: { dataSourceId: id } },
      // openapi-fetch sends FormData as is, with the browser's boundary.
      body: uploadForm(req) as unknown as components['schemas']['UploadForm'],
      bodySerializer: passFormData,
    }),
  )
}

export async function previewUpload(id: string, file: File): Promise<UploadPreview> {
  return unwrap(
    await api.POST('/api/v1/datasources/{dataSourceId}/uploads/preview', {
      params: { path: { dataSourceId: id } },
      body: uploadForm({ file }) as unknown as components['schemas']['UploadForm'],
      bodySerializer: passFormData,
    }),
  )
}
