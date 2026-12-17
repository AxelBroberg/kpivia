// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { components } from '@/api/schema.gen'

import type { DashboardDefinition } from './model'

export type DashboardFilter = NonNullable<DashboardDefinition['filters']>[number]
export type FilterOp = DashboardFilter['op']
export type FilterType = DashboardFilter['type']
type SemanticFilter = NonNullable<components['schemas']['SemanticQuery']['filters']>[number]

/** What the viewer typed or picked, per filter id. Never stored. */
export type FilterValues = Record<string, string>

export const FILTER_TYPES: FilterType[] = ['text', 'number', 'date', 'boolean']

export const FILTER_OPS: Record<FilterType, FilterOp[]> = {
  text: ['eq', 'neq', 'in', 'not_in', 'contains', 'starts_with'],
  number: ['eq', 'neq', 'gt', 'gte', 'lt', 'lte', 'between', 'in'],
  date: ['eq', 'gt', 'gte', 'lt', 'lte', 'between'],
  boolean: ['eq'],
}

/** Operators taking a list ("a, b") or a pair ("from, to") in one text box. */
const LIST_OPS: FilterOp[] = ['in', 'not_in', 'between']

export function isListOp(op: FilterOp): boolean {
  return LIST_OPS.includes(op)
}

function scalar(type: FilterType, raw: string): string | number | boolean | undefined {
  const v = raw.trim()
  if (v === '') return undefined
  if (type === 'number') {
    const n = Number(v)
    return Number.isFinite(n) ? n : undefined
  }
  if (type === 'boolean') return v === 'true'
  return v
}

/** The values of a filter for the semantic query, or undefined when unset or invalid. */
export function filterValues(
  f: DashboardFilter,
  raw: string | undefined,
): (string | number | boolean)[] | undefined {
  if (raw === undefined) return undefined
  const parts = isListOp(f.op) ? raw.split(',') : [raw]
  const values = parts.map((p) => scalar(f.type, p)).filter((v) => v !== undefined)
  if (values.length === 0) return undefined
  if (f.op === 'between') return values.length === 2 ? values : undefined
  return values
}

/**
 * The filters to add to a question built on `modelId`: every dashboard filter
 * that has a value and maps a field of that model.
 */
export function semanticFiltersFor(
  filters: readonly DashboardFilter[],
  values: FilterValues,
  modelId: string,
): SemanticFilter[] {
  const out: SemanticFilter[] = []
  for (const f of filters) {
    const mapping = f.mappings.find((m) => m.modelId === modelId)
    const v = filterValues(f, values[f.id])
    if (mapping && v) out.push({ field: mapping.field, op: f.op, values: v })
  }
  return out
}

/** The dimension a card breaks its result down by, for click cross-filtering. */
export interface CrossFilterSource {
  modelId: string
  field: string
}

/**
 * The values after a mark was clicked on a card broken down by `source`: the
 * first filter that maps that field of that model (and takes one value) is set
 * to the mark. Clicking the same mark again clears it. Returns undefined when
 * no filter applies.
 */
export function crossFilterValues(
  filters: readonly DashboardFilter[],
  values: FilterValues,
  source: CrossFilterSource,
  mark: string,
): FilterValues | undefined {
  const f = filters.find(
    (x) =>
      x.type === 'text' &&
      (x.op === 'eq' || x.op === 'in') &&
      x.mappings.some((m) => m.modelId === source.modelId && m.field === source.field),
  )
  if (!f || mark === '') return undefined
  if (values[f.id] === mark) {
    return Object.fromEntries(Object.entries(values).filter(([id]) => id !== f.id))
  }
  return { ...values, [f.id]: mark }
}

/** Initial values: the filters' defaults as text. */
export function defaultValues(filters: readonly DashboardFilter[]): FilterValues {
  const out: FilterValues = {}
  for (const f of filters) {
    const d: unknown = f.default
    if (Array.isArray(d)) out[f.id] = d.map(String).join(', ')
    else if (typeof d === 'string' || typeof d === 'number' || typeof d === 'boolean') {
      out[f.id] = String(d)
    }
  }
  return out
}

/** A stable key for the values that matter to a model, for query caching. */
export function filtersKey(filters: readonly SemanticFilter[]): string {
  return JSON.stringify(filters)
}
