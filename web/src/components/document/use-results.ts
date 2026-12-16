// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { createContext, useContext } from 'react'

import { myPermissionsQueryOptions } from '@/api/access'
import { runDocumentQuery } from '@/api/documents'
import { modelsQueryOptions, runSemanticQuery } from '@/api/semantic'
import { runSql } from '@/api/sql'
import { withModelFormats } from '@/viz/model-format'
import type { QueryResult as VizResult, ResultColumn } from '@/viz/types'

import { isRunnable, parseQuery, semanticBody, type DocQuery, type StoredQuery } from './model'

/** Everything the document runs lives under these keys, so one call can refresh it all. */
const SQL_KEY = ['document', 'sql'] as const
const SEMANTIC_KEY = ['semantic', 'run'] as const

/**
 * True while the query panel is open: the panel runs what it edits, so blocks and
 * the data panel wait instead of running every half-typed statement.
 */
export const RunsPausedContext = createContext(false)

/**
 * The saved version of the document being shown. A query that is unchanged
 * since the last save runs through the document's own endpoint, which needs
 * only the right to read the document; an edited one is run ad hoc, which
 * needs the query builder.
 */
export interface SavedDocument {
  id: string
  version: number
  /** The stored query of each saved query ID, as JSON. */
  queries: ReadonlyMap<string, string>
}

export const SavedDocumentContext = createContext<SavedDocument | undefined>(undefined)

export function savedDocument(
  id: string,
  version: number,
  queries: readonly { id: string; query: unknown }[],
): SavedDocument {
  return { id, version, queries: new Map(queries.map((q) => [q.id, JSON.stringify(q.query)])) }
}

/** The cache key of a saved query's result from the document endpoint. */
export const savedResultKey = (saved: SavedDocument, queryId: string) =>
  ['document', 'run', saved.id, saved.version, queryId] as const

/** Whether the caller may use the query builder; false until known. */
export function useCanQuery() {
  const perms = useQuery(myPermissionsQueryOptions)
  return perms.data?.includes('query.builder') === true
}

const FIVE_MINUTES = 5 * 60_000

export function resultKey(q: DocQuery) {
  return q.kind === 'sql'
    ? ([...SQL_KEY, q.dataSourceId, q.sql] as const)
    : ([...SEMANTIC_KEY, semanticBody(q)] as const)
}

/**
 * The result of a stored query, run with the viewer's own permissions. Saved
 * queries run through the document endpoint, so viewers need nothing beyond
 * read access; edited ones use the builder's endpoints, whose semantic runs
 * share their cache entry with the query panel so a query is not run twice.
 */
export function useQueryResult(stored: StoredQuery | undefined, pausedNow?: boolean) {
  const inherited = useContext(RunsPausedContext)
  const paused = pausedNow ?? inherited
  const saved = useContext(SavedDocumentContext)
  const perms = useQuery(myPermissionsQueryOptions)
  const canQuery = perms.data?.includes('query.builder') === true
  const models = useQuery({ ...modelsQueryOptions, enabled: canQuery })
  const query = stored ? parseQuery(stored.query) : undefined
  const runnable = query !== undefined && isRunnable(query)
  // Unchanged since the last save, or the caller cannot run anything else.
  const useSaved =
    saved !== undefined &&
    stored !== undefined &&
    saved.queries.has(stored.id) &&
    (saved.queries.get(stored.id) === JSON.stringify(stored.query) || !canQuery)
  const needsModels = query?.kind !== 'sql' && canQuery
  const key =
    query && runnable
      ? useSaved
        ? savedResultKey(saved, stored.id)
        : resultKey(query)
      : (['document', 'idle'] as const)
  return useQuery({
    queryKey: key,
    queryFn: async ({ signal }): Promise<VizResult> => {
      if (!query) throw new Error('no query')
      const formats = (models.data ?? []).map((m) => m.model)
      if (useSaved) {
        const result = (await runDocumentQuery(saved.id, stored.id, signal)) as VizResult
        return query.kind === 'sql' ? result : withModelFormats(result, formats)
      }
      if (query.kind === 'sql') {
        return runSql({
          dataSourceId: query.dataSourceId,
          sql: query.sql,
          queryId: crypto.randomUUID(),
          signal,
        }) as Promise<VizResult>
      }
      return withModelFormats(await runSemanticQuery(semanticBody(query), signal), formats)
    },
    enabled: !paused && runnable && !perms.isPending && (!needsModels || !models.isPending),
    retry: false,
    refetchOnWindowFocus: false,
    // A query set to refresh on open always asks again; others reuse a recent result.
    staleTime: stored?.refreshOnOpen ? 0 : FIVE_MINUTES,
  })
}

/** Re-runs every query of the document that is on screen. */
export function refreshAll(queryClient: QueryClient) {
  return queryClient.invalidateQueries({
    predicate: (q) =>
      (q.queryKey[0] === 'semantic' && q.queryKey[1] === 'run') ||
      (q.queryKey[0] === 'document' && (q.queryKey[1] === 'sql' || q.queryKey[1] === 'run')),
  })
}

export function useRefreshAll() {
  const queryClient = useQueryClient()
  return () => refreshAll(queryClient)
}

/** Keeps the given columns, in the given order; unknown names are skipped. */
export function projectColumns(result: VizResult, fields: readonly string[]): VizResult {
  const idx = fields.map((f) => result.columns.findIndex((c) => c.name === f)).filter((i) => i >= 0)
  const columns = idx.map((i) => result.columns[i]) as ResultColumn[]
  return {
    ...result,
    columns,
    data: idx.map((i) => result.data[i] ?? []),
  }
}
