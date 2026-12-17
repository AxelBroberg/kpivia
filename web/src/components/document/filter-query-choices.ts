// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { shapeOf, type ColumnShape } from './combine'
import { filterQueriesValid } from './filter-query'
import type { DocumentDefinition, StoredQuery } from './model'

/** A query a filter may take its values from, with the columns it returns. */
export interface FilterQueryChoice {
  query: StoredQuery
  columns: ColumnShape[]
}

/**
 * The queries that the filters of the query `selfId` may use: ordinary
 * semantic queries that select something, other than itself, and that leave
 * the document without a cycle and within the depth limit.
 */
export function filterQueryChoices(d: DocumentDefinition, selfId: string): FilterQueryChoice[] {
  return d.queries.flatMap((query) => {
    if (query.id === selfId) return []
    const columns = shapeOf(query.query)
    if (!columns || columns.length === 0) return []
    // The document as it would be with a filter of `selfId` on this query.
    const probe = d.queries.map((q) =>
      q.id === selfId
        ? { id: q.id, query: { ...q.query, filters: [...filtersList(q), refTo(query.id)] } }
        : { id: q.id, query: q.query },
    )
    if (!filterQueriesValid(probe)) return []
    return [{ query, columns }]
  })
}

const refTo = (id: string) => ({ field: '', op: 'in_query', query: id })
const filtersList = (q: StoredQuery): unknown[] =>
  Array.isArray(q.query.filters) ? (q.query.filters as unknown[]) : []
