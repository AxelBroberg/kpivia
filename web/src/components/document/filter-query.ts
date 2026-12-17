// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Filters on the result of another query (ADR-0029): the pure side. A filter
 * `{field, op: 'in_query' | 'not_in_query', query, column?}` of a stored
 * semantic query takes its values from another semantic query of the same
 * document; `{field, op: 'cmp_query', cmp, query, column?}` compares the field
 * with the single value of one. The server resolves it when the saved document runs; this tells
 * the author early, and keeps ad hoc runs of an edited query from sending a
 * shape the semantic API does not know.
 *
 * This file has no imports so that the document model can use it.
 */

/** Most levels a query may depend on another through such filters. */
export const MAX_FILTER_QUERY_DEPTH = 2

/** Most such filters one query holds. */
export const MAX_FILTER_QUERIES = 5

type Loose = Record<string, unknown>

const isQueryOp = (op: unknown) => op === 'in_query' || op === 'not_in_query' || op === 'cmp_query'

function filtersOf(query: Loose): Loose[] {
  return Array.isArray(query.filters)
    ? (query.filters as unknown[]).filter((f): f is Loose => typeof f === 'object' && f !== null)
    : []
}

/** The filters of a stored query that take their values from another query. */
export function queryFilterRefs(query: Loose): { query: string; column?: string }[] {
  if (query.kind === 'sql' || query.kind === 'combine') return []
  return filtersOf(query)
    .filter((f) => isQueryOp(f.op))
    .map((f) => ({
      query: typeof f.query === 'string' ? f.query : '',
      ...(typeof f.column === 'string' && f.column ? { column: f.column } : {}),
    }))
}

/** Whether a stored query has a filter on the result of another query. */
export const hasQueryFilters = (query: Loose): boolean => queryFilterRefs(query).length > 0

/**
 * The query without its filters on the result of another query, for the runs
 * of an edited query: those apply after saving, when the server can resolve
 * them from the stored document.
 */
export function withoutQueryFilters<Q extends Loose>(query: Q): Q {
  if (!hasQueryFilters(query)) return query
  const filters = filtersOf(query).filter((f) => !isQueryOp(f.op))
  const rest = Object.fromEntries(Object.entries(query).filter(([k]) => k !== 'filters'))
  return (filters.length > 0 ? { ...rest, filters } : rest) as Q
}

/** The query without its filters that use the query `id` (which is being removed). */
export function withoutFiltersOn<Q extends Loose>(query: Q, id: string): Q {
  if (!queryFilterRefs(query).some((r) => r.query === id)) return query
  const filters = filtersOf(query).filter((f) => !(isQueryOp(f.op) && f.query === id))
  const rest = Object.fromEntries(Object.entries(query).filter(([k]) => k !== 'filters'))
  return (filters.length > 0 ? { ...rest, filters } : rest) as Q
}

interface Stored {
  id: string
  query: Loose
}

/**
 * Whether the queries, as the server will check them, depend on each other
 * without a cycle and at most MAX_FILTER_QUERY_DEPTH levels deep.
 */
export function filterQueriesValid(queries: readonly Stored[]): boolean {
  const byId = new Map(queries.map((q) => [q.id, q]))
  const depth = (id: string, path: readonly string[]): number => {
    if (path.includes(id)) return Infinity
    const q = byId.get(id)
    if (!q) return 0
    const next = [...path, id]
    return queryFilterRefs(q.query).reduce((d, r) => Math.max(d, depth(r.query, next) + 1), 0)
  }
  return queries.every((q) => depth(q.id, []) <= MAX_FILTER_QUERY_DEPTH)
}
