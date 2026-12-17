// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Page filters and input controls (ADR-0029). A page filter of a report tab is
 * a condition on one semantic field, added (AND) to every stored semantic
 * query of the document that uses the same model whenever a block of the tab
 * runs. The definition holds the field, operator and type; a viewer's answer
 * to a filter that has a control is session state (the URL as `f.<id>=`) and
 * is never stored. The shapes and limits mirror the Go validator in
 * internal/content/document_pagefilters.go.
 */

import type { DocumentDefinition, DocumentReport, Result } from './model'
import { nextId } from './model'
import {
  MAX_PROMPT_LABEL,
  MAX_PROMPT_VALUES,
  answerFits,
  parseValue,
  promptOpTakesList,
  valueText,
  type Answers,
  type DocumentPrompt,
  type PromptType,
  type PromptValue,
} from './prompts'

export const MAX_PAGE_FILTERS = 20

export type PageFilterOp =
  | 'eq'
  | 'neq'
  | 'in'
  | 'not_in'
  | 'gt'
  | 'gte'
  | 'lt'
  | 'lte'
  | 'between'
  | 'contains'
  | 'not_contains'
  | 'starts_with'

export type PageFilterControl = 'dropdown' | 'multiselect' | 'daterange' | 'text'

/** Where a filter applies: absent or `'report'` is every block of the tab, `{ sectionId }` the blocks of that section. */
export type PageFilterScope = 'report' | { sectionId: string }

export interface PageFilter {
  id: string
  /** A semantic field, `model.field`. */
  field: string
  op: PageFilterOp
  type: PromptType
  /** The author's value: fixed without a control, the default with one. */
  value?: PromptValue[]
  label?: string
  /** How a viewer answers the filter; absent means the filter is fixed. */
  control?: PageFilterControl
  /**
   * A stored query of the document whose first column (and optional second,
   * the label) lists the choices of a dropdown or multiselect; absent means
   * the distinct values of the field. It only supplies the choices.
   */
  valuesQueryId?: string
  /** Absent (or `'report'`) means the whole tab. */
  scope?: PageFilterScope
}

/** The section a filter is limited to; undefined when it applies to the whole tab. */
export const filterSection = (f: PageFilter): string | undefined =>
  typeof f.scope === 'object' ? f.scope.sectionId : undefined

/** The 1-based position of the section a filter is scoped to, among the tab's sections (undefined: whole tab). */
export function filterSectionNumber(
  f: PageFilter,
  sections: readonly { id: string }[],
): number | undefined {
  const id = filterSection(f)
  const i = id === undefined ? -1 : sections.findIndex((s) => s.id === id)
  return i < 0 ? undefined : i + 1
}

/**
 * The filters a block in `sectionId` (undefined outside any section) runs with:
 * those of the whole tab, and those scoped to its own section.
 */
export const filtersForSection = (
  filters: readonly PageFilter[],
  sectionId?: string,
): PageFilter[] =>
  filters.filter((f) => {
    const s = filterSection(f)
    return s === undefined || s === sectionId
  })

/** The operators each value type offers, in the order they are listed. */
export const PAGE_FILTER_OPS: Record<PromptType, readonly PageFilterOp[]> = {
  text: ['eq', 'neq', 'in', 'not_in', 'contains', 'not_contains', 'starts_with'],
  number: ['eq', 'neq', 'in', 'not_in', 'gt', 'gte', 'lt', 'lte', 'between'],
  date: ['eq', 'gt', 'gte', 'lt', 'lte', 'between'],
  boolean: ['eq'],
}

/** The controls that fit an operator and type, the most useful first. */
export function controlsFor(type: PromptType, op: PageFilterOp): PageFilterControl[] {
  if (op === 'in' || op === 'not_in') return ['multiselect']
  if (op === 'between') return type === 'date' ? ['daterange'] : []
  return type === 'text' ? ['dropdown', 'text'] : ['dropdown']
}

export const pageFiltersOf = (r: DocumentReport | undefined): PageFilter[] => r?.pageFilters ?? []

export const filterModel = (field: string): string => {
  const i = field.indexOf('.')
  return i > 0 && i < field.length - 1 ? field.slice(0, i) : ''
}

/** The filter as the prompt-shaped object the value controls and checks take. */
export function asPrompt(f: PageFilter): DocumentPrompt {
  return {
    id: f.id,
    label: f.label ?? f.field,
    type: f.type,
    multi: promptOpTakesList(f.op),
    optional: true,
  }
}

/** Whether values fit the filter: its type, one value (two for between, 1 to 1000 for in and not_in). */
export function filterValuesFit(
  f: PageFilter,
  values: readonly PromptValue[] | undefined,
): boolean {
  if (!values || !answerFits(asPrompt(f), values)) return false
  return f.op !== 'between' || values.length === 2
}

/** The values a filter applies with: the viewer's answer for a filter with a control, else the author's. */
export function effectiveValues(f: PageFilter, answers: Answers): PromptValue[] | undefined {
  const given = f.control ? answers[f.id] : undefined
  if (given && filterValuesFit(f, given)) return given
  return filterValuesFit(f, f.value) ? f.value : undefined
}

/** The models a stored semantic query uses, from its measures, dimensions, filters and sorts. */
export function queryModels(query: Record<string, unknown>): Set<string> {
  const out = new Set<string>()
  const add = (field: unknown) => {
    if (typeof field !== 'string') return
    const m = filterModel(field)
    if (m) out.add(m)
  }
  if (Array.isArray(query.measures)) query.measures.forEach(add)
  for (const key of ['dimensions', 'filters', 'sort']) {
    const list = query[key]
    if (Array.isArray(list)) {
      for (const it of list as { field?: unknown }[]) add(it.field)
    }
  }
  return out
}

/** The page filters that apply to a stored query: a semantic one that uses the filter's model. */
export function applicableFilters(
  query: Record<string, unknown>,
  filters: readonly PageFilter[],
  sectionId?: string,
): PageFilter[] {
  if (query.kind === 'sql' || filters.length === 0) return []
  const models = queryModels(query)
  return filtersForSection(filters, sectionId).filter((f) => models.has(filterModel(f.field)))
}

/**
 * The query with the conditions of its page filters added after its own
 * filters. The server does the same for stored queries; this is for edited
 * queries that run ad hoc.
 */
export function applyPageFilters<Q extends Record<string, unknown>>(
  query: Q,
  filters: readonly PageFilter[],
  answers: Answers,
  sectionId?: string,
): Q {
  const conditions = applicableFilters(query, filters, sectionId).flatMap((f) => {
    const values = effectiveValues(f, answers)
    return values ? [{ field: f.field, op: f.op, values }] : []
  })
  if (conditions.length === 0) return query
  const own = Array.isArray(query.filters) ? (query.filters as unknown[]) : []
  return { ...query, filters: [...own, ...conditions] }
}

/** What to send to the run endpoint: the answers to the filters that apply (to the block's section too) and have a control. */
export function pageFilterPayload(
  query: Record<string, unknown>,
  filters: readonly PageFilter[],
  answers: Answers,
  sectionId?: string,
): { id: string; values: PromptValue[] }[] {
  return applicableFilters(query, filters, sectionId).flatMap((f) => {
    const values = answers[f.id]
    return f.control && values && filterValuesFit(f, values) ? [{ id: f.id, values }] : []
  })
}

/** Every answer of the report's filters that fits, for an export. */
export function exportPageFilters(
  filters: readonly PageFilter[],
  answers: Answers,
): { id: string; values: PromptValue[] }[] {
  return filters.flatMap((f) => {
    const values = answers[f.id]
    return f.control && values && filterValuesFit(f, values) ? [{ id: f.id, values }] : []
  })
}

/** Answers given in the URL as `f.<id>=value` (repeat the key for several values). */
export function pageAnswersFromSearch(
  filters: readonly PageFilter[],
  search: URLSearchParams,
): Answers {
  const out: Answers = {}
  for (const f of filters) {
    if (!f.control) continue
    const values = search
      .getAll(`f.${f.id}`)
      .map((r) => parseValue(f.type, r))
      .filter((v): v is PromptValue => v !== undefined)
      .slice(0, MAX_PROMPT_VALUES)
    if (filterValuesFit(f, values)) out[f.id] = values
  }
  return out
}

/** The query string with the `f.<id>` entries replaced by the given answers; other entries stay. */
export function searchWithPageAnswers(
  search: string,
  filters: readonly PageFilter[],
  answers: Answers,
): string {
  const params = new URLSearchParams(search)
  for (const key of [...params.keys()]) if (key.startsWith('f.')) params.delete(key)
  for (const f of filters) {
    for (const v of f.control ? (answers[f.id] ?? []) : []) params.append(`f.${f.id}`, String(v))
  }
  const out = params.toString()
  return out ? `?${out}` : ''
}

/** The text of a filter's values for a chip: up to three, then a count. */
export function valuesSummary(
  values: readonly PromptValue[] | undefined,
  range = false,
): string | undefined {
  if (!values || values.length === 0) return undefined
  const labels = values.map(valueText)
  return labels.length > 3
    ? `${labels.slice(0, 3).join(', ')} +${String(labels.length - 3)}`
    : labels.join(range ? ' – ' : ', ')
}

// Definition edits.

/** A copy of `o` without one key. */
export const omit = <T extends object, K extends keyof T>(o: T, key: K): Omit<T, K> =>
  Object.fromEntries(Object.entries(o).filter(([k]) => k !== key)) as Omit<T, K>

const clamp = (s: string, max: number) => s.slice(0, max)

const allFilters = (d: DocumentDefinition) => d.reports.flatMap((r) => pageFiltersOf(r))

function updateFilters(
  d: DocumentDefinition,
  reportId: string,
  fn: (list: PageFilter[]) => PageFilter[],
): DocumentDefinition {
  if (!d.reports.some((r) => r.id === reportId)) return d
  return {
    ...d,
    reports: d.reports.map((r) => {
      if (r.id !== reportId) return r
      const next = fn(pageFiltersOf(r))
      const rest = omit(r, 'pageFilters')
      return next.length > 0 ? { ...rest, pageFilters: next } : rest
    }),
  }
}

/** Adds a filter on a field (ids are unique across the document); a type's first operator starts it. */
export function addPageFilter(
  d: DocumentDefinition,
  reportId: string,
  field: string,
  type: PromptType,
): Result {
  const report = d.reports.find((r) => r.id === reportId)
  if (!report || pageFiltersOf(report).length >= MAX_PAGE_FILTERS || filterModel(field) === '') {
    return { definition: d }
  }
  const op = PAGE_FILTER_OPS[type][0] ?? 'eq'
  const id = nextId(
    'f',
    allFilters(d).map((f) => f.id),
  )
  const control = controlsFor(type, op)[0]
  const filter: PageFilter = {
    id,
    field: clamp(field, 200),
    op,
    type,
    ...(control ? { control } : {}),
  }
  return {
    definition: updateFilters(d, reportId, (list) => [...list, filter]),
    id,
  }
}

/** Changes a filter; a change of field, type or operator drops what no longer fits (value, control). */
export function updatePageFilter(
  d: DocumentDefinition,
  reportId: string,
  id: string,
  patch: Partial<Omit<PageFilter, 'id'>>,
): DocumentDefinition {
  return updateFilters(d, reportId, (list) =>
    list.map((f) => {
      if (f.id !== id) return f
      const next: PageFilter = { ...f, ...patch }
      if (patch.label !== undefined) {
        const label = clamp(patch.label, MAX_PROMPT_LABEL)
        if (label.trim() === '') delete next.label
        else next.label = label
      }
      if (next.type !== f.type && !PAGE_FILTER_OPS[next.type].includes(next.op)) {
        next.op = PAGE_FILTER_OPS[next.type][0] ?? 'eq'
      }
      if (next.type !== f.type || next.op !== f.op) {
        if (!filterValuesFit(next, next.value)) delete next.value
        if (next.control && !controlsFor(next.type, next.op).includes(next.control)) {
          const c = controlsFor(next.type, next.op)[0]
          if (c) next.control = c
          else delete next.control
        }
      }
      if ('control' in patch && patch.control === undefined) delete next.control
      // Only a list control has choices to supply.
      if (next.control !== 'dropdown' && next.control !== 'multiselect') delete next.valuesQueryId
      if ('valuesQueryId' in patch && !patch.valuesQueryId) delete next.valuesQueryId
      if ('scope' in patch && (patch.scope === undefined || patch.scope === 'report'))
        delete next.scope
      if (patch.value?.length === 0) delete next.value
      return next
    }),
  )
}

export function removePageFilter(
  d: DocumentDefinition,
  reportId: string,
  id: string,
): DocumentDefinition {
  return updateFilters(d, reportId, (list) => list.filter((f) => f.id !== id))
}

/** Replaces the page filters of one report (an empty list removes the property). */
export function setPageFilters(
  d: DocumentDefinition,
  reportId: string,
  filters: readonly PageFilter[],
): DocumentDefinition {
  // A filter whose values do not fit is saved without them: the server refuses those.
  const clean = filters.slice(0, MAX_PAGE_FILTERS).map((f) => {
    if (f.value === undefined || filterValuesFit(f, f.value)) return f
    return omit(f, 'value')
  })
  return updateFilters(d, reportId, () => clean)
}

/** The short name of a filter: its label, or the field's own name. */
export const filterName = (f: PageFilter): string =>
  f.label ?? f.field.slice(f.field.indexOf('.') + 1)
