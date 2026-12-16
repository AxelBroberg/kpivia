// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { createContext, useContext } from 'react'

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

const FIVE_MINUTES = 5 * 60_000

export function resultKey(q: DocQuery) {
  return q.kind === 'sql'
    ? ([...SQL_KEY, q.dataSourceId, q.sql] as const)
    : ([...SEMANTIC_KEY, semanticBody(q)] as const)
}

/**
 * The result of a stored query, run with the viewer's own permissions through
 * the existing endpoints. Semantic runs share their cache entry with the
 * builder in the query panel, so a query is not run twice.
 */
export function useQueryResult(stored: StoredQuery | undefined, pausedNow?: boolean) {
  const inherited = useContext(RunsPausedContext)
  const paused = pausedNow ?? inherited
  const models = useQuery(modelsQueryOptions)
  const query = stored ? parseQuery(stored.query) : undefined
  const runnable = query !== undefined && isRunnable(query)
  const needsModels = query?.kind !== 'sql'
  return useQuery({
    queryKey: query && runnable ? resultKey(query) : ['document', 'idle'],
    queryFn: async ({ signal }): Promise<VizResult> => {
      if (!query) throw new Error('no query')
      if (query.kind === 'sql') {
        return runSql({
          dataSourceId: query.dataSourceId,
          sql: query.sql,
          queryId: crypto.randomUUID(),
          signal,
        }) as Promise<VizResult>
      }
      return withModelFormats(
        await runSemanticQuery(semanticBody(query), signal),
        (models.data ?? []).map((m) => m.model),
      )
    },
    enabled: !paused && runnable && (!needsModels || !models.isPending),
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
      (q.queryKey[0] === 'document' && q.queryKey[1] === 'sql'),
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
