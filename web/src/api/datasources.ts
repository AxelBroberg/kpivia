// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, ApiError, unwrap } from './client'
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

/**
 * Files above this size are sent in pieces of this size, so that they pass
 * proxies that cap one request (Cloudflare's free plan stops at 100 MB).
 */
export const PIECE_BYTES = 32 * 1024 * 1024

const PIECE_ATTEMPTS = 3

/** Pieces already sent, so that previewing and then loading sends them once. */
const sent = new WeakMap<File, { sourceId: string; uploadId: string }>()

async function sendPiece(id: string, uploadId: string, offset: number, piece: Blob) {
  for (let attempt = 1; ; attempt++) {
    try {
      unwrap(
        await api.PUT('/api/v1/datasources/{dataSourceId}/uploads/pending/{uploadId}', {
          params: { path: { dataSourceId: id, uploadId }, query: { offset } },
          headers: { 'Content-Type': 'application/octet-stream' },
          body: piece as unknown as string,
          bodySerializer: (body: unknown) => body as Blob,
        }),
      )
      return
    } catch (error) {
      // A dropped connection or a gateway error: the same piece can be sent again.
      const passing = !(error instanceof ApiError) || error.status >= 500
      if (!passing || attempt >= PIECE_ATTEMPTS) throw error
    }
  }
}

async function sendInPieces(
  id: string,
  file: File,
  onProgress?: (fraction: number) => void,
): Promise<string> {
  const earlier = sent.get(file)
  if (earlier?.sourceId === id) return earlier.uploadId
  const { uploadId } = unwrap(
    await api.POST('/api/v1/datasources/{dataSourceId}/uploads/pending', {
      params: { path: { dataSourceId: id } },
      body: { fileName: file.name, size: file.size },
    }),
  )
  for (let offset = 0; offset < file.size; offset += PIECE_BYTES) {
    onProgress?.(offset / file.size)
    await sendPiece(id, uploadId, offset, file.slice(offset, offset + PIECE_BYTES))
  }
  onProgress?.(1)
  sent.set(file, { sourceId: id, uploadId })
  return uploadId
}

/** Sends a request about a file, first sending a large file in pieces. */
async function withFile<T>(
  id: string,
  file: File,
  onProgress: ((fraction: number) => void) | undefined,
  send: (uploadId: string | undefined) => Promise<T>,
): Promise<T> {
  if (file.size <= PIECE_BYTES) return send(undefined)
  try {
    return await send(await sendInPieces(id, file, onProgress))
  } catch (error) {
    // The pieces have expired: send them again next time.
    if (error instanceof ApiError && error.status === 404) sent.delete(file)
    throw error
  }
}

/** Builds the multipart body; the server needs the fields before the file. */
export function uploadForm(
  req: Partial<UploadRequest> & { file: File },
  uploadId?: string,
): FormData {
  const form = new FormData()
  if (req.table) form.append('table', req.table)
  if (req.mode) form.append('mode', req.mode)
  if (req.retentionDays) form.append('retentionDays', String(req.retentionDays))
  if (uploadId) {
    form.append('uploadId', uploadId)
    form.append('fileName', req.file.name)
  } else {
    form.append('file', req.file)
  }
  return form
}

const passFormData = (body: unknown) => body as FormData

export async function uploadFile(
  id: string,
  req: UploadRequest,
  onProgress?: (fraction: number) => void,
): Promise<UploadTable> {
  return withFile(id, req.file, onProgress, async (uploadId) => {
    const table = unwrap(
      await api.POST('/api/v1/datasources/{dataSourceId}/uploads', {
        params: { path: { dataSourceId: id } },
        // openapi-fetch sends FormData as is, with the browser's boundary.
        body: uploadForm(req, uploadId) as unknown as components['schemas']['UploadForm'],
        bodySerializer: passFormData,
      }),
    )
    // The server removes the pieces once they are loaded.
    sent.delete(req.file)
    return table
  })
}

export async function previewUpload(
  id: string,
  file: File,
  onProgress?: (fraction: number) => void,
): Promise<UploadPreview> {
  return withFile(id, file, onProgress, async (uploadId) =>
    unwrap(
      await api.POST('/api/v1/datasources/{dataSourceId}/uploads/preview', {
        params: { path: { dataSourceId: id } },
        body: uploadForm({ file }, uploadId) as unknown as { file?: string },
        bodySerializer: passFormData,
      }),
    ),
  )
}
