// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMemo } from 'react'

import { isMeasure } from '@/viz/result'

import type { MergeQuery } from './merge'
import type { DocumentDefinition } from './model'
import { useQueryResults } from './use-results'

/** The dimensions of each query of the document, from its result (run, or cached from the blocks). */
export function useMergeQueries(definition: DocumentDefinition) {
  const results = useQueryResults(definition.queries)
  const queries = useMemo<MergeQuery[]>(
    () =>
      definition.queries.map((q, i) => ({
        id: q.id,
        name: q.name,
        dimensions: (results.data[i]?.columns ?? [])
          .filter((c) => !isMeasure(c) && c.type !== 'json')
          .map((c) => ({ name: c.name, label: c.label ?? c.name, type: c.type })),
      })),
    [definition.queries, results.data],
  )
  return { queries, loading: results.isLoading }
}
