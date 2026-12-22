// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import type { components } from './schema.gen'
import { api, ApiError, unwrap } from './client'

export type Document = components['schemas']['Document']
export type ApiDocumentDefinition = components['schemas']['DocumentDefinition']

/** Documents the caller can open: the root and every visible collection. */
export const documentsQueryOptions = queryOptions({
  queryKey: ['content', 'document'],
  queryFn: async ({ signal }) => {
    const collections = unwrap(await api.GET('/api/v1/collections', { signal })).items
    const places: (string | undefined)[] = [undefined, ...collections.map((c) => c.id)]
    const lists = await Promise.all(
      places.map(async (collectionId) =>
        unwrap(
          await api.GET('/api/v1/content', {
            params: { query: { kind: 'document', collectionId } },
            signal,
          }),
        ).items.map((item) => item),
      ),
    )
    return lists.flat().sort((a, b) => a.name.localeCompare(b.name))
  },
})

/** Saved questions the caller can read: the root and every visible collection. */
export const questionsQueryOptions = queryOptions({
  queryKey: ['content', 'question-list'],
  queryFn: async ({ signal }) => {
    const collections = unwrap(await api.GET('/api/v1/collections', { signal })).items
    const places: (string | undefined)[] = [undefined, ...collections.map((c) => c.id)]
    const lists = await Promise.all(
      places.map(async (collectionId) =>
        unwrap(
          await api.GET('/api/v1/content', {
            params: { query: { kind: 'question', collectionId } },
            signal,
          }),
        ).items.map((item) => item),
      ),
    )
    return lists.flat().sort((a, b) => a.name.localeCompare(b.name))
  },
})

export const documentQueryOptions = (documentId: string) =>
  queryOptions({
    queryKey: ['document', documentId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/documents/{documentId}', {
          params: { path: { documentId } },
          signal,
        }),
      ),
  })

export async function createDocument(name: string, definition: ApiDocumentDefinition) {
  return unwrap(await api.POST('/api/v1/documents', { body: { name, definition } }))
}

/** Saves a new version; the server refuses (409) when the document changed since `version`. */
export async function saveDocument(input: {
  id: string
  version: number
  name: string
  definition: ApiDocumentDefinition
}) {
  return unwrap(
    await api.PUT('/api/v1/documents/{documentId}', {
      params: { path: { documentId: input.id } },
      body: { version: input.version, name: input.name, definition: input.definition },
    }),
  )
}

/**
 * Runs a query stored in the saved document, as the caller. Needs only the
 * right to read the document; the server reads the query from the saved
 * definition, so nothing but its ID is sent.
 */
export async function runDocumentQuery(
  documentId: string,
  queryId: string,
  signal?: AbortSignal,
  prompts?: { id: string; values: (string | number | boolean)[] }[],
  drill?: { hierarchyId: string; values: (string | number | boolean)[] },
  page?: {
    reportId: string
    answers: { id: string; values: (string | number | boolean)[] }[]
    /** The section of the block, so that the page filters scoped to it apply. */
    sectionId?: string
  },
) {
  return unwrap(
    await api.POST('/api/v1/documents/{documentId}/queries/{queryId}/run', {
      params: { path: { documentId, queryId } },
      body: {
        cache: 'use',
        ...(prompts && prompts.length > 0 ? { prompts } : {}),
        // Only a hierarchy of the saved document and plain values: the server builds the query.
        ...(drill ? { drill } : {}),
        // The report tab whose page filters apply, and the answers to those with a control.
        ...(page
          ? {
              reportId: page.reportId,
              ...(page.sectionId ? { sectionId: page.sectionId } : {}),
              ...(page.answers.length > 0 ? { pageFilters: page.answers } : {}),
            }
          : {}),
      },
      signal,
    }),
  )
}

/**
 * The choices of a page filter control whose saved definition names a values
 * query, run as the caller. The server finds the filter and the query in the
 * saved document; only the report and an optional search are sent.
 */
export async function listPageFilterValues(
  documentId: string,
  reportId: string,
  filterId: string,
  signal?: AbortSignal,
  search?: string,
) {
  return unwrap(
    await api.POST('/api/v1/documents/{documentId}/page-filters/{filterId}/values', {
      params: { path: { documentId, filterId } },
      body: { reportId, ...(search ? { search } : {}) },
      signal,
    }),
  )
}

export type ExportRequest = components['schemas']['ExportDocumentRequest']

function exportError(response: Response, error: unknown) {
  const problem = error as { status?: number } | undefined
  return new ApiError(response.status, problem?.status ? (problem as never) : undefined)
}

/** The file of an export: a PDF, an Excel workbook or CSV, as the body asks. */
export async function exportDocument(documentId: string, body: ExportRequest) {
  const { data, error, response } = await api.POST('/api/v1/documents/{documentId}/export', {
    params: { path: { documentId } },
    body,
    parseAs: 'blob',
  })
  if (data === undefined || !response.ok) throw exportError(response, error)
  return data
}

/** The first pages of the PDF the same request would give. */
export async function previewDocumentExport(
  documentId: string,
  body: ExportRequest,
  signal?: AbortSignal,
) {
  const { data, error, response } = await api.POST(
    '/api/v1/documents/{documentId}/export/preview',
    { params: { path: { documentId } }, body, signal },
  )
  if (data === undefined) throw exportError(response, error)
  return data
}
