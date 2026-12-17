// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useContext, useMemo } from 'react'

import { api, unwrap } from '@/api/client'
import { listPageFilterValues } from '@/api/documents'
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
import { NO_PROMPTS, SavedDocumentContext, useCanQuery, useQueryResult } from './use-results'

export interface Choice {
  value: PromptValue
  label: string
}

export interface Choices {
  items: Choice[]
  status: 'ready' | 'loading' | 'error'
  /** The source had more values than are listed. */
  truncated?: boolean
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
 * as the viewer), or of a semantic field: read with the query builder, or, for
 * a viewer, from the saved document, which lists the fields it offers. A
 * cascading field list read with the query builder is narrowed by the parent's
 * answer (`parentAnswer`) as an ordinary typed filter of the semantic query, so
 * the server binds the values and applies the viewer's own permissions and row
 * policies. A viewer gets the same narrowing from the saved document: the
 * request names the prompt and the parent's answer, and the server builds the
 * filter on the parent's stored field itself.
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
  const savedId = useContext(SavedDocumentContext)?.id
  // The parent's answer, as the saved document's endpoint takes it: text.
  const parent = narrow ? narrow.values.map(String) : undefined
  const promptId = parent ? prompt.id : undefined
  const fromDocument = useQuery({
    queryKey: ['documents', savedId, 'field-values', field, promptId ?? null, parent ?? null],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/documents/{documentId}/field-values', {
          params: {
            path: { documentId: savedId ?? '' },
            query: { field: field ?? '', ...(parent ? { promptId, parent } : {}) },
          },
          signal,
        }),
      ),
    enabled: field !== undefined && !canQuery && savedId !== undefined,
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: 5 * 60_000,
  })
  const fromBuilder = useQuery({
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
    const fromField = canQuery ? fromBuilder : fromDocument
    const q = source.kind === 'query' ? fromQuery : fromField
    if (q.isError) return { status: 'error', items: [] }
    if (!q.data) {
      // Without the builder a field list comes from the saved document; with
      // no saved document there is nothing to wait for.
      return source.kind === 'field' && !canQuery && savedId === undefined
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
  }, [source, prompt.type, fromQuery, fromBuilder, fromDocument, canQuery, savedId])
}

/**
 * The choices of a page filter from its values query, asked of the server as
 * the viewer: the server reads the filter and the query from the saved
 * document and runs it with the viewer's own access and data policies, so only
 * the report and the filter are named here. Disabled (undefined) when `enabled`
 * is false.
 */
export function usePageFilterValues(
  documentId: string,
  version: number,
  reportId: string,
  filterId: string,
  type: PromptType,
  enabled: boolean,
): Choices | undefined {
  const q = useQuery({
    queryKey: ['document', 'page-filter-values', documentId, version, reportId, filterId],
    queryFn: ({ signal }) => listPageFilterValues(documentId, reportId, filterId, signal),
    enabled,
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: 60_000,
  })
  return useMemo(() => {
    if (!enabled) return undefined
    if (q.isError) return { status: 'error', items: [] }
    if (!q.data) return { status: 'loading', items: [] }
    const items: Choice[] = []
    for (const v of q.data.values) {
      const value = coerce(type, v.value)
      if (value !== undefined) items.push({ value, label: v.label })
    }
    return { status: 'ready', items, truncated: q.data.truncated }
  }, [enabled, q.isError, q.data, type])
}
