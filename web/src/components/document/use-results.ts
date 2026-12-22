// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQueries, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { createContext, useContext } from 'react'

import { myPermissionsQueryOptions } from '@/api/access'
import { runDocumentQuery } from '@/api/documents'
import { modelsQueryOptions, runSemanticQuery } from '@/api/semantic'
import { runSql } from '@/api/sql'
import { withModelFormats, withQueryRoles } from '@/viz/model-format'
import type { QueryResult as VizResult, ResultColumn } from '@/viz/types'

import type { Drill } from './hierarchies'
import { adHocSql } from './sql-variables'
import { effectiveQuery } from './combine'
import { withoutQueryFilters } from './filter-query'
import { isRunnable, parseQuery, semanticBody, type DocQuery, type StoredQuery } from './model'
import {
  applicableFilters,
  applyPageFilters,
  filterSection,
  pageFilterPayload,
  type PageFilter,
} from './page-filters'
import {
  applyPrompts,
  promptPayload,
  queryPromptIds,
  unanswered,
  type Answers,
  type DocumentPrompt,
} from './prompts'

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
  /** The saved prompts, as JSON: the server substitutes answers by these. */
  prompts: string
  /** The saved hierarchies, as JSON: the server drills by these. */
  hierarchies: string
  /** The saved page filters of each report, as JSON: the server filters by these. */
  pageFilters: ReadonlyMap<string, string>
}

export const SavedDocumentContext = createContext<SavedDocument | undefined>(undefined)

export function savedDocument(
  id: string,
  version: number,
  queries: readonly { id: string; query: unknown }[],
  prompts: readonly unknown[] = [],
  hierarchies: readonly unknown[] = [],
  reports: readonly { id: string; pageFilters?: readonly unknown[] }[] = [],
): SavedDocument {
  return {
    id,
    version,
    queries: new Map(queries.map((q) => [q.id, JSON.stringify(q.query)])),
    prompts: JSON.stringify(prompts),
    hierarchies: JSON.stringify(hierarchies),
    pageFilters: new Map(reports.map((r) => [r.id, JSON.stringify(r.pageFilters ?? [])])),
  }
}

/** The cache key of a saved query's result from the document endpoint; `asked` is its prompt answers. */
export const savedResultKey = (saved: SavedDocument, queryId: string, asked = '') =>
  ['document', 'run', saved.id, saved.version, queryId, asked] as const

/**
 * The prompts of the open document and the viewer's answers. `ready` is false
 * until the viewer has been asked (when the document opens); queries that use a
 * prompt wait for that and for an answer to every required prompt they use.
 */
export interface PromptState {
  prompts: readonly DocumentPrompt[]
  answers: Answers
  ready: boolean
}

export const NO_PROMPTS: PromptState = { prompts: [], answers: {}, ready: true }
export const PromptsContext = createContext<PromptState>(NO_PROMPTS)

/** Whether a stored query waits for prompt answers, and the answers it runs with. */
export function promptRun(query: Record<string, unknown>, ps: PromptState) {
  const ids = queryPromptIds(query)
  const payload = promptPayload(query, ps.prompts, ps.answers)
  const waiting = ids.size > 0 && (!ps.ready || unanswered(ps.prompts, ps.answers, ids).length > 0)
  return { waiting, payload, asked: payload.length > 0 ? JSON.stringify(payload) : '' }
}

/**
 * The page filters of the shown report tab and the viewer's answers to them
 * (session state, never stored). Every block query that uses a filter's model
 * runs with the filter added.
 */
export interface PageFilterState {
  reportId: string
  filters: readonly PageFilter[]
  answers: Answers
}

export const NO_PAGE_FILTERS: PageFilterState = { reportId: '', filters: [], answers: {} }
export const PageFiltersContext = createContext<PageFilterState>(NO_PAGE_FILTERS)

/** What a stored query runs with from the page filters: the answers to send and the cache key part. */
export function pageRun(query: Record<string, unknown>, pf: PageFilterState, sectionId?: string) {
  const applicable = applicableFilters(query, pf.filters, sectionId)
  const applies = applicable.length > 0
  const payload = pageFilterPayload(query, pf.filters, pf.answers, sectionId)
  // The section is named to the server only when a filter scoped to it applies.
  const section = applicable.some((f) => filterSection(f) !== undefined) ? sectionId : undefined
  return {
    applies,
    payload,
    section,
    asked: applies
      ? `|page:${pf.reportId}${section ? `:${section}` : ''}:${JSON.stringify(payload)}`
      : '',
  }
}

/** Whether the caller may use the query builder; false until known. */
export function useCanQuery() {
  const perms = useQuery(myPermissionsQueryOptions)
  return perms.data?.includes('query.builder') === true
}

const FIVE_MINUTES = 5 * 60_000

export function resultKey(q: DocQuery) {
  if (q.kind === 'combine') return ['document', 'combine', q.op, q.left, q.right] as const
  return q.kind === 'sql'
    ? ([...SQL_KEY, q.dataSourceId, q.sql] as const)
    : ([...SEMANTIC_KEY, semanticBody(q)] as const)
}

/**
 * The query whose prompts and page filters a stored query is asked with: for
 * a combined query, a stand-in for its saved operands; otherwise the query.
 */
export function askingQuery(
  query: Record<string, unknown>,
  saved: SavedDocument | undefined,
): Record<string, unknown> {
  if (query.kind !== 'combine') return query
  return effectiveQuery(query, (id) => {
    const json = saved?.queries.get(id)
    return json ? (JSON.parse(json) as Record<string, unknown>) : undefined
  })
}

/** What every run of a stored query depends on, read once per component. */
function useRunEnv(pausedNow?: boolean, promptState?: PromptState, pageState?: PageFilterState) {
  const inherited = useContext(RunsPausedContext)
  const inheritedPrompts = useContext(PromptsContext)
  const inheritedPage = useContext(PageFiltersContext)
  const saved = useContext(SavedDocumentContext)
  const perms = useQuery(myPermissionsQueryOptions)
  const canQuery = perms.data?.includes('query.builder') === true
  const models = useQuery({ ...modelsQueryOptions, enabled: canQuery })
  return {
    paused: pausedNow ?? inherited,
    ps: promptState ?? inheritedPrompts,
    pf: pageState ?? inheritedPage,
    saved,
    canQuery,
    permsPending: perms.isPending,
    models: models.data,
    modelsPending: models.isPending,
  }
}

type RunEnv = ReturnType<typeof useRunEnv>

/** The query options (key, run and when) of one stored query. */
function runOptions(
  env: RunEnv,
  stored: StoredQuery | undefined,
  drill?: Drill,
  sectionId?: string,
) {
  const { ps, pf, saved, canQuery } = env
  // A combined query asks what its operands ask: the server runs each with the same answers.
  const asking = stored ? askingQuery(stored.query, saved) : undefined
  const run = asking ? promptRun(asking, ps) : undefined
  const page = asking ? pageRun(asking, pf, sectionId) : undefined
  // An edited query runs ad hoc with the answers already in its filters.
  const query = stored ? parseQuery(stored.query) : undefined
  // An edited statement with `{{variables}}` is written out with the answers (or the defaults).
  const adHoc =
    query?.kind === 'sql' ? adHocSql(query.sql, query.variables, ps.prompts, ps.answers) : undefined
  const resolved =
    query?.kind === 'semantic'
      ? applyPageFilters(
          // Filters on the result of another query apply after saving: the server resolves them.
          withoutQueryFilters(applyPrompts(query, ps.prompts, ps.answers)),
          pf.filters,
          pf.answers,
          sectionId,
        )
      : query?.kind === 'sql'
        ? adHoc === undefined
          ? undefined
          : { ...query, sql: adHoc }
        : query
  let runnable = resolved !== undefined && isRunnable(resolved)
  // Unchanged since the last save, or the caller cannot run anything else. A query that
  // asks prompts runs by the saved prompts, so they must be unchanged too.
  const usesPrompts = (run?.payload.length ?? 0) > 0 || queryPromptIds(asking ?? {}).size > 0
  const useSaved =
    saved !== undefined &&
    stored !== undefined &&
    saved.queries.has(stored.id) &&
    (!usesPrompts || saved.prompts === JSON.stringify(ps.prompts)) &&
    // The same holds for page filters: the server filters by the saved ones.
    (!page?.applies || saved.pageFilters.get(pf.reportId) === JSON.stringify(pf.filters)) &&
    (saved.queries.get(stored.id) === JSON.stringify(stored.query) || !canQuery)
  // A combined query is only ever run by the server, from the saved document.
  if (resolved?.kind === 'combine' && !useSaved) runnable = false
  const needsModels = resolved?.kind !== 'sql' && canQuery
  // A drill is built by the server from the saved query and hierarchies: it never runs ad hoc.
  const drillKey = drill ? `|drill:${JSON.stringify(drill)}` : ''
  const key =
    resolved && runnable
      ? useSaved
        ? savedResultKey(saved, stored.id, (run?.asked ?? '') + (page?.asked ?? '') + drillKey)
        : resultKey(resolved)
      : (['document', 'idle'] as const)
  return {
    queryKey: key,
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<VizResult> => {
      if (!resolved) throw new Error('no query')
      const formats = (env.models ?? []).map((m) => m.model)
      if (useSaved) {
        const result = (await runDocumentQuery(
          saved.id,
          stored.id,
          signal,
          run?.payload,
          drill,
          page?.applies
            ? { reportId: pf.reportId, answers: page.payload, sectionId: page.section }
            : undefined,
        )) as VizResult
        if (resolved.kind === 'sql') return result
        const shown = withModelFormats(result, formats)
        return resolved.kind === 'semantic' ? withQueryRoles(shown, resolved) : shown
      }
      if (resolved.kind === 'combine')
        throw new Error('a combined query runs from the saved document')
      if (resolved.kind === 'sql') {
        return runSql({
          dataSourceId: resolved.dataSourceId,
          sql: resolved.sql,
          queryId: crypto.randomUUID(),
          signal,
        })
      }
      const body = semanticBody(resolved)
      return withQueryRoles(withModelFormats(await runSemanticQuery(body, signal), formats), body)
    },
    enabled:
      !env.paused &&
      !run?.waiting &&
      runnable &&
      (!drill || useSaved) &&
      !env.permsPending &&
      (!needsModels || !env.modelsPending),
    retry: false,
    refetchOnWindowFocus: false,
    // A query set to refresh on open always asks again; others reuse a recent result.
    staleTime: stored?.refreshOnOpen ? 0 : FIVE_MINUTES,
  }
}

/**
 * The result of a stored query, run with the viewer's own permissions. Saved
 * queries run through the document endpoint, so viewers need nothing beyond
 * read access; edited ones use the builder's endpoints, whose semantic runs
 * share their cache entry with the query panel so a query is not run twice.
 */
export function useQueryResult(
  stored: StoredQuery | undefined,
  pausedNow?: boolean,
  promptState?: PromptState,
  pageState?: PageFilterState,
  sectionId?: string,
) {
  const env = useRunEnv(pausedNow, promptState, pageState)
  return useQuery(runOptions(env, stored, undefined, sectionId))
}

/**
 * The results of several stored queries (a block that merges queries), in the
 * order given. `sectionId` is the section of the block, so that the page
 * filters scoped to it apply.
 */
export function useQueryResults(
  stored: readonly (StoredQuery | undefined)[],
  drill?: Drill,
  sectionId?: string,
) {
  const env = useRunEnv()
  return useQueries({
    queries: stored.map((s) => runOptions(env, s, drill, sectionId)),
    combine: (results) => ({
      data: results.map((r) => r.data),
      isError: results.some((r) => r.isError),
      isLoading: results.some((r) => r.data === undefined),
    }),
  })
}

const isDocumentRun = (q: { queryKey: readonly unknown[] }) =>
  (q.queryKey[0] === 'semantic' && q.queryKey[1] === 'run') ||
  (q.queryKey[0] === 'document' && (q.queryKey[1] === 'sql' || q.queryKey[1] === 'run'))

/** Re-runs every query of the document that is on screen. */
export function refreshAll(queryClient: QueryClient) {
  return queryClient.invalidateQueries({ predicate: isDocumentRun })
}

/**
 * Marks every result of the document stale without running anything: the next
 * query to be shown (for new prompt answers) runs again instead of reusing a
 * result from earlier answers.
 */
export function markStale(queryClient: QueryClient) {
  return queryClient.invalidateQueries({ predicate: isDocumentRun, refetchType: 'none' })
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
