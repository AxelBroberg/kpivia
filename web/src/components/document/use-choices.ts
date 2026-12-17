// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'

import { runSemanticQuery } from '@/api/semantic'

import { findQuery, type DocumentDefinition } from './model'
import {
  MAX_PROMPT_VALUES,
  cascadeFilter,
  promptsOf,
  valueText,
  type DocumentPrompt,
  type PromptType,
  type PromptValue,
} from './prompts'
import { NO_PROMPTS, useCanQuery, useQueryResult } from './use-results'

export interface Choice {
  value: PromptValue
  label: string
}

export interface Choices {
  items: Choice[]
  status: 'ready' | 'loading' | 'error'
}

/** A value read from a result cell, in the prompt's type; undefined when it does not fit. */
function coerce(type: PromptType, v: unknown): PromptValue | undefined {
  if (v === null || v === undefined) return undefined
  if (type === 'number') {
    const n = typeof v === 'number' ? v : Number(v)
    return Number.isFinite(n) ? n : undefined
  }
  if (type === 'boolean') return typeof v === 'boolean' ? v : undefined
  const text = typeof v === 'string' ? v : JSON.stringify(v)
  return type === 'date' ? text.slice(0, 10) : text
}

/**
 * The choices of a list-of-values prompt: its static items, or the distinct
 * values of a column of one of the document's stored queries (run like a block,
 * as the viewer), or of a semantic field (needs the query builder). A
 * cascading field list is narrowed by the parent's answer (`parentAnswer`)
 * as an ordinary typed filter of the semantic query, so the server binds the
 * values and applies the viewer's own permissions and row policies.
 */
export function useChoices(
  prompt: DocumentPrompt,
  definition: DocumentDefinition,
  parentAnswer?: readonly PromptValue[],
): Choices | undefined {
  const source = prompt.values
  const canQuery = useCanQuery()
  // The list's own query asks no prompts: they would depend on each other.
  const stored = source?.kind === 'query' ? findQuery(definition, source.queryId) : undefined
  const fromQuery = useQueryResult(stored, false, NO_PROMPTS)
  const field = source?.kind === 'field' ? `${source.model}.${source.field}` : undefined
  const narrow = cascadeFilter(prompt, promptsOf(definition), parentAnswer)
  const fromField = useQuery({
    queryKey: ['semantic', 'run', 'prompt-values', field, narrow ?? null],
    queryFn: ({ signal }) =>
      runSemanticQuery(
        {
          dimensions: [{ field: field ?? '' }],
          measures: [],
          ...(narrow ? { filters: [narrow] } : {}),
          limit: 1000,
        },
        signal,
      ),
    enabled: field !== undefined && canQuery,
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: 5 * 60_000,
  })
  return useMemo(() => {
    if (!source) return undefined
    const distinct = (column: unknown[] | undefined): Choice[] => {
      const seen = new Set<PromptValue>()
      for (const v of column ?? []) {
        const c = coerce(prompt.type, v)
        if (c !== undefined) seen.add(c)
        if (seen.size >= MAX_PROMPT_VALUES) break
      }
      return [...seen].map((value) => ({ value, label: valueText(value) }))
    }
    if (source.kind === 'static') {
      return {
        status: 'ready',
        items: source.items.map((i) => ({ value: i.value, label: i.label ?? valueText(i.value) })),
      }
    }
    const q = source.kind === 'query' ? fromQuery : fromField
    if (q.isError) return { status: 'error', items: [] }
    if (!q.data) {
      // A field list needs the builder permission; without it there is nothing to wait for.
      return source.kind === 'field' && !canQuery
        ? { status: 'error', items: [] }
        : { status: 'loading', items: [] }
    }
    const idx = q.data.columns.findIndex((c) =>
      source.kind === 'query' ? c.name === source.column : true,
    )
    return {
      status: 'ready',
      items: distinct(idx >= 0 ? q.data.data[idx] : undefined),
    }
  }, [source, prompt.type, fromQuery, fromField, canQuery])
}
