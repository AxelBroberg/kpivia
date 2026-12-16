// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type Collection = components['schemas']['Collection']
export type ContentItem = components['schemas']['ContentItem']
export type Question = components['schemas']['Question']
export type QuestionDefinition = components['schemas']['QuestionDefinition']
export type VersionSummary = components['schemas']['VersionSummary']
export type VersionChange = components['schemas']['VersionChange']
export type SearchResult = components['schemas']['SearchResult']

export const collectionsQueryOptions = queryOptions({
  queryKey: ['content', 'collections'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/collections', { signal })).items,
})

/** Items directly in a collection, or at the root when collectionId is undefined. */
export const contentQueryOptions = (collectionId: string | undefined) =>
  queryOptions({
    queryKey: ['content', 'items', collectionId ?? 'root'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/content', {
          params: { query: collectionId ? { collectionId } : {} },
          signal,
        }),
      ).items,
  })

export const questionQueryOptions = (questionId: string) =>
  queryOptions({
    queryKey: ['content', 'question', questionId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/questions/{questionId}', {
          params: { path: { questionId } },
          signal,
        }),
      ),
  })

export const versionsQueryOptions = (questionId: string) =>
  queryOptions({
    queryKey: ['content', 'question', questionId, 'versions'],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/questions/{questionId}/versions', {
          params: { path: { questionId } },
          signal,
        }),
      ).items,
  })

export const diffQueryOptions = (questionId: string, from: number, to: number) =>
  queryOptions({
    queryKey: ['content', 'question', questionId, 'diff', from, to],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/questions/{questionId}/diff', {
          params: { path: { questionId }, query: { from, to } },
          signal,
        }),
      ).items,
  })

export const searchQueryOptions = (q: string) =>
  queryOptions({
    queryKey: ['content', 'search', q],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/search', {
          params: { query: { q, limit: 8, signals: true } },
          signal,
        }),
      ).items,
    staleTime: 15_000,
  })

/** Display form of a JSON value in a version diff. */
export function formatChangeValue(value: unknown): string {
  if (value === undefined) return '—'
  return typeof value === 'string' ? value : JSON.stringify(value)
}

/** Saves a question privately (no collection); the caller gets `manage`. */
export async function createQuestion(name: string, definition: QuestionDefinition) {
  return unwrap(await api.POST('/api/v1/questions', { body: { name, definition } }))
}
