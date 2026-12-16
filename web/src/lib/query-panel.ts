// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Pure logic of the document query panel: result objects, filters with typed
 * values and the object tree. It builds on lib/query-builder (typing of values,
 * operator arity, the semantic query shape) and does not repeat it.
 */

import type { DataType } from '@/api/semantic'

import {
  MAX_LIMIT,
  arity,
  fromQuery,
  isTemporal,
  toQuery,
  typedValue,
  type BuilderDimension,
  type BuilderField,
  type BuilderState,
  type FilterOp,
  type SemanticQuery,
} from './query-builder'

/** A filter as edited: one raw text per value, so a value may hold a comma. */
export interface PanelFilter {
  id: string
  field: string
  op: FilterOp
  values: string[]
  /** The prompt (id) that supplies the value when the document opens; `values` is then unused. */
  prompt?: string
}

type StoredFilter = NonNullable<SemanticQuery['filters']>[number]

export type PanelState = Omit<BuilderState, 'filters'> & { filters: PanelFilter[] }

/** Operators a person may ask for; the compiler does not take every one of them yet. */
export type PanelOp = FilterOp | 'not_between' | 'ends_with'

export interface OpChoice {
  op: PanelOp
  /** False for an operator the semantic compiler cannot run; shown disabled with a note. */
  supported: boolean
}

const UNSUPPORTED: ReadonlySet<PanelOp> = new Set(['not_between', 'ends_with'])

const TEXT_OPS: PanelOp[] = [
  'eq',
  'neq',
  'in',
  'not_in',
  'gt',
  'gte',
  'lt',
  'lte',
  'between',
  'not_between',
  'contains',
  'not_contains',
  'starts_with',
  'ends_with',
  'is_null',
  'not_null',
]
const ORDERED_OPS: PanelOp[] = [
  'eq',
  'neq',
  'in',
  'not_in',
  'gt',
  'gte',
  'lt',
  'lte',
  'between',
  'not_between',
  'is_null',
  'not_null',
]
const BOOLEAN_OPS: PanelOp[] = ['eq', 'neq', 'is_null', 'not_null']

/** The operators of a value type, in the order a person expects them. */
export function panelOpsFor(type: DataType): OpChoice[] {
  const ops = type === 'string' ? TEXT_OPS : type === 'boolean' ? BOOLEAN_OPS : ORDERED_OPS
  return ops.map((op) => ({ op, supported: !UNSUPPORTED.has(op) }))
}

/** The kind of input a value of this type is typed into. */
export type InputKind = 'text' | 'number' | 'date' | 'datetime' | 'boolean'

export function inputKind(type: DataType): InputKind {
  switch (type) {
    case 'integer':
    case 'decimal':
    case 'float':
      return 'number'
    case 'date':
      return 'date'
    case 'timestamp':
    case 'timestamptz':
      return 'datetime'
    case 'boolean':
      return 'boolean'
    default:
      return 'text'
  }
}

export const panelArity = (op: PanelOp) => (op === 'not_between' ? 'two' : arity(op as FilterOp))

export const EMPTY_PANEL: PanelState = {
  measures: [],
  dimensions: [],
  filters: [],
  sort: undefined,
  limit: 1000,
}

/** The panel state of a stored query; values of a filter keep their own text. */
export function fromPanelQuery(query: SemanticQuery | undefined): PanelState {
  const base = fromQuery(query)
  return {
    ...base,
    filters: (query?.filters ?? []).map((f) => {
      const prompt = (f as { prompt?: unknown }).prompt
      return {
        id: crypto.randomUUID(),
        field: f.field,
        op: f.op,
        values: (f.values ?? []).map(String),
        ...(typeof prompt === 'string' && prompt ? { prompt } : {}),
      }
    }),
  }
}

function typedValues(f: PanelFilter, type: DataType): (string | number | boolean)[] {
  return f.values
    .map((v) => v.trim())
    .filter((v) => v !== '')
    .map((v) => typedValue(v, type))
}

/** Whether a filter has what its operator needs. */
export function panelFilterComplete(f: PanelFilter, type: DataType): boolean {
  // The value is asked when the document opens, so there is nothing to type yet.
  if (f.prompt) return true
  const n = typedValues(f, type).length
  switch (arity(f.op)) {
    case 'none':
      return true
    case 'one':
      return n === 1
    case 'two':
      return n === 2
    case 'many':
      return n >= 1
  }
}

/**
 * The query to store: every complete filter, also while nothing is selected
 * yet. Half-typed filters are left out so they do not cause an error.
 */
export function toStoredQuery(
  state: PanelState,
  fields: ReadonlyMap<string, BuilderField>,
): SemanticQuery {
  const base = toQuery({ ...state, filters: [] }, fields) ?? {
    measures: [],
    dimensions: [],
    limit: clampLimit(state.limit),
  }
  const filters = state.filters.flatMap((f) => {
    const field = fields.get(f.field)
    if (!field || !panelFilterComplete(f, field.type)) return []
    if (f.prompt) return [{ field: f.field, op: f.op, prompt: f.prompt } as StoredFilter]
    const values = typedValues(f, field.type)
    return [{ field: f.field, op: f.op, ...(values.length > 0 ? { values } : {}) }]
  })
  return filters.length > 0 ? { ...base, filters } : base
}

/** The query that can run: it needs at least one result object. */
export function runnable(query: SemanticQuery): boolean {
  return (query.measures?.length ?? 0) > 0 || (query.dimensions?.length ?? 0) > 0
}

export function clampLimit(n: number): number {
  return Math.min(Math.max(Math.trunc(n) || 0, 1), MAX_LIMIT)
}

/** Result objects, dimensions first as the result columns are. */
export function resultRefs(state: PanelState): string[] {
  return [...state.dimensions.map((d) => d.field), ...state.measures]
}

/** Adds a result object; a date is grouped by month, which is what charts want. */
export function addResult(state: PanelState, field: BuilderField, index?: number): PanelState {
  if (resultRefs(state).includes(field.ref)) return state
  if (field.kind === 'measure') {
    return { ...state, measures: insertAt(state.measures, field.ref, index) }
  }
  const grain = isTemporal(field)
    ? (field.grains.find((g) => g === 'month') ?? field.grains[0])
    : undefined
  const dim: BuilderDimension = grain ? { field: field.ref, grain } : { field: field.ref }
  return { ...state, dimensions: insertAt(state.dimensions, dim, index) }
}

function insertAt<T>(list: readonly T[], item: T, index: number | undefined): T[] {
  const at = index === undefined ? list.length : Math.min(Math.max(index, 0), list.length)
  return [...list.slice(0, at), item, ...list.slice(at)]
}

export function removeResult(state: PanelState, ref: string): PanelState {
  const sort = state.sort?.field === ref ? undefined : state.sort
  return {
    ...state,
    measures: state.measures.filter((m) => m !== ref),
    dimensions: state.dimensions.filter((d) => d.field !== ref),
    sort,
  }
}

/** Moves a result object within its own kind (dimensions and measures keep their columns apart). */
export function moveResult(
  state: PanelState,
  kind: 'dimension' | 'measure',
  from: number,
  to: number,
): PanelState {
  const move = <T>(list: readonly T[]): T[] => {
    if (from < 0 || from >= list.length) return [...list]
    const item = list[from] as T
    const without = list.filter((_, i) => i !== from)
    const at = Math.min(Math.max(to > from ? to - 1 : to, 0), without.length)
    return [...without.slice(0, at), item, ...without.slice(at)]
  }
  return kind === 'measure'
    ? { ...state, measures: move(state.measures) }
    : { ...state, dimensions: move(state.dimensions) }
}

export function setGrain(state: PanelState, ref: string, grain: BuilderDimension['grain']) {
  return {
    ...state,
    dimensions: state.dimensions.map((d) =>
      d.field === ref ? (grain ? { field: d.field, grain } : { field: d.field }) : d,
    ),
  }
}

/** A new filter on a field: "is" with nothing typed yet. */
export function newFilter(field: BuilderField): PanelFilter {
  const op: FilterOp = 'eq'
  return {
    id: crypto.randomUUID(),
    field: field.ref,
    op,
    values: [field.type === 'boolean' ? 'true' : ''],
  }
}

/** Changes the operator and fits the typed values to what it takes. */
export function withOp(f: PanelFilter, op: FilterOp, type: DataType): PanelFilter {
  const kept = f.values.filter((v) => v.trim() !== '')
  switch (arity(op)) {
    case 'none':
      return { ...f, op, values: [] }
    case 'one':
      return { ...f, op, values: [kept[0] ?? defaultValue(type)] }
    case 'two':
      return { ...f, op, values: [kept[0] ?? '', kept[1] ?? ''] }
    case 'many':
      return { ...f, op, values: kept }
  }
}

const defaultValue = (type: DataType) => (type === 'boolean' ? 'true' : '')

/** The distinct, trimmed list entries to add from typed or pasted text (comma or newline separated). */
export function splitEntries(text: string): string[] {
  return text
    .split(/[,\n]/)
    .map((v) => v.trim())
    .filter((v) => v !== '')
}

export type GroupId = 'dimensions' | 'details' | 'time' | 'measures'

export interface ObjectGroup {
  id: GroupId
  fields: BuilderField[]
}

const DETAIL = /descr|comment|note|memo|remark|text|url|email|phone|address/i

/**
 * Where a field sits in the object tree. The models have no folders of their
 * own, so objects are grouped by role: measures; dates and times; details
 * (descriptive text such as a description, address or e-mail); and the rest
 * as dimensions.
 */
export function groupOf(f: BuilderField): GroupId {
  if (f.kind === 'measure') return 'measures'
  if (isTemporal(f)) return 'time'
  if (f.type === 'string' && DETAIL.test(f.name) && !/(^|_)(id|key|code)$/i.test(f.name)) {
    return 'details'
  }
  return 'dimensions'
}

const GROUP_ORDER: GroupId[] = ['dimensions', 'details', 'time', 'measures']

/** The object tree for one model (or all), narrowed by a search over label, name and description. */
export function objectTree(
  fields: readonly BuilderField[],
  opts: { model?: string; search?: string } = {},
): ObjectGroup[] {
  const q = (opts.search ?? '').trim().toLowerCase()
  const shown = fields.filter(
    (f) =>
      (!opts.model || f.model === opts.model) &&
      (q === '' ||
        f.label.toLowerCase().includes(q) ||
        f.name.toLowerCase().includes(q) ||
        (f.description ?? '').toLowerCase().includes(q)),
  )
  return GROUP_ORDER.map((id) => ({ id, fields: shown.filter((f) => groupOf(f) === id) })).filter(
    (g) => g.fields.length > 0,
  )
}

/** The model a query reads, when every object it uses belongs to one model. */
export function modelOf(state: PanelState, byRef: ReadonlyMap<string, BuilderField>) {
  const models = new Set(
    resultRefs(state).flatMap((r) => {
      const f = byRef.get(r)
      return f ? [f.model] : []
    }),
  )
  return models.size === 1 ? [...models][0] : undefined
}
