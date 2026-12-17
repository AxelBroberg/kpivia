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

/**
 * Prints one report tab of the saved document as a PDF, as the caller. Only the
 * report id and the prompt answers are sent: the server loads the stored
 * document, runs its stored queries and lays it out with the paginated report
 * engine, so a client cannot supply a query or a layout.
 */
export async function exportDocumentPdf(
  documentId: string,
  reportId: string,
  prompts?: { id: string; values: (string | number | boolean)[] }[],
  signal?: AbortSignal,
  pageFilters?: { id: string; values: (string | number | boolean)[] }[],
) {
  const { data, error, response } = await api.POST('/api/v1/documents/{documentId}/export', {
    params: { path: { documentId } },
    body: {
      reportId,
      format: 'pdf',
      ...(prompts && prompts.length > 0 ? { prompts } : {}),
      ...(pageFilters && pageFilters.length > 0 ? { pageFilters } : {}),
    },
    parseAs: 'blob',
    signal,
  })
  if (data === undefined || !response.ok) {
    const problem = error as { detail?: string; title?: string; status?: number } | undefined
    throw new ApiError(response.status, problem?.status ? (problem as never) : undefined)
  }
  // The generated type of a binary body is string; parseAs 'blob' gives a Blob.
  return data as unknown as Blob
}
