// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { DataType, SemanticModel, TimeGrain } from '@/api/semantic'
import type { components } from '@/api/schema.gen'

export type SemanticQuery = components['schemas']['SemanticQuery']
export type FilterOp = components['schemas']['SemanticFilterOp']

/** The operators of the Explore builder; the document query panel offers all of `FilterOp`. */
export type ExploreOp = Exclude<FilterOp, 'not_between' | 'ends_with'>

export type FieldKind = 'dimension' | 'measure'

/** One field a user can pick, flattened from the semantic models. */
export interface BuilderField {
  /** `model.field`, as the query API names it. */
  ref: string
  model: string
  modelLabel: string
  name: string
  label: string
  /** What the model says the field means; shown as help in the query panel. */
  description?: string
  kind: FieldKind
  /** Data type; metrics and most measures are numbers. */
  type: DataType
  /** Grains offered for temporal dimensions. */
  grains: readonly TimeGrain[]
  /** A measure whose column a query can also group by. */
  groupable?: boolean
}

export const ALL_GRAINS: readonly TimeGrain[] = ['day', 'week', 'month', 'quarter', 'year']

const TEMPORAL: ReadonlySet<DataType> = new Set(['date', 'timestamp', 'timestamptz'])

export function isTemporal(f: BuilderField): boolean {
  return f.kind === 'dimension' && TEMPORAL.has(f.type)
}

/** Flattens models into pickable fields; hidden measures and metrics are left out. */
export function buildFields(models: readonly SemanticModel[]): BuilderField[] {
  const out: BuilderField[] = []
  for (const { model } of models) {
    const modelLabel = model.label ?? model.name
    for (const d of model.dimensions ?? []) {
      if (d.hidden) continue
      out.push({
        ref: `${model.name}.${d.name}`,
        model: model.name,
        modelLabel,
        name: d.name,
        label: d.label ?? d.name,
        ...(d.description ? { description: d.description } : {}),
        kind: 'dimension',
        type: d.type,
        grains: (d.time_grains?.length ? d.time_grains : ALL_GRAINS).filter((g) =>
          ALL_GRAINS.includes(g),
        ),
      })
    }
    for (const m of model.measures ?? []) {
      if (m.hidden) continue
      out.push({
        ref: `${model.name}.${m.name}`,
        model: model.name,
        modelLabel,
        name: m.name,
        label: m.label ?? m.name,
        ...(m.description ? { description: m.description } : {}),
        kind: 'measure',
        type: m.agg === 'count' || m.agg === 'count_distinct' ? 'integer' : 'decimal',
        grains: [],
        // The server's rule: the sum, average or median of one plain column.
        ...((m.agg === 'sum' || m.agg === 'avg' || m.agg === 'median') &&
        m.column &&
        !m.expr &&
        !m.filters?.length
          ? { groupable: true }
          : {}),
      })
    }
    for (const m of model.metrics ?? []) {
      out.push({
        ref: `${model.name}.${m.name}`,
        model: model.name,
        modelLabel,
        name: m.name,
        label: m.label ?? m.name,
        ...(m.description ? { description: m.description } : {}),
        kind: 'measure',
        type: 'decimal',
        grains: [],
      })
    }
  }
  return out
}

export interface BuilderDimension {
  field: string
  grain?: TimeGrain
}

export interface BuilderFilter {
  id: string
  field: string
  op: FilterOp
  /** Raw text from the input; split and typed by `toQuery`. */
  value: string
}

export interface BuilderSort {
  /** Field ref, with the grain of a selected temporal dimension. */
  field: string
  grain?: TimeGrain
  desc: boolean
}

export interface BuilderState {
  measures: string[]
  dimensions: BuilderDimension[]
  filters: BuilderFilter[]
  sort: BuilderSort | undefined
  limit: number
}

export const EMPTY_STATE: BuilderState = {
  measures: [],
  dimensions: [],
  filters: [],
  sort: undefined,
  limit: 1000,
}

export const MAX_LIMIT = 10000

/** Operators offered per kind of value, in the order a person expects them. */
export function opsFor(type: DataType): ExploreOp[] {
  switch (type) {
    case 'string':
      return [
        'eq',
        'neq',
        'in',
        'not_in',
        'contains',
        'not_contains',
        'starts_with',
        'is_null',
        'not_null',
      ]
    case 'boolean':
      return ['eq', 'neq', 'is_null', 'not_null']
    default:
      return [
        'eq',
        'neq',
        'gt',
        'gte',
        'lt',
        'lte',
        'between',
        'in',
        'not_in',
        'is_null',
        'not_null',
      ]
  }
}

export function arity(op: FilterOp): 'none' | 'one' | 'two' | 'many' {
  switch (op) {
    case 'is_null':
    case 'not_null':
      return 'none'
    case 'between':
    case 'not_between':
      return 'two'
    case 'in':
    case 'not_in':
      return 'many'
    default:
      return 'one'
  }
}

const SAFE_INTEGER = /^-?\d{1,15}$/
const DECIMAL = /^-?\d+(\.\d+)?$/

/** Types one raw value for the API. Numbers beyond 15 digits stay strings, which stay exact. */
export function typedValue(raw: string, type: DataType): string | number | boolean {
  const v = raw.trim()
  switch (type) {
    case 'integer':
      return SAFE_INTEGER.test(v) ? Number(v) : v
    case 'decimal':
    case 'float':
      return DECIMAL.test(v) && v.replace(/^-/, '').length <= 15 ? Number(v) : v
    case 'boolean':
      return v.toLowerCase() === 'true'
    default:
      return v
  }
}

/** The values of a filter, split by comma for lists and ranges. Empty entries are dropped. */
export function filterValues(f: BuilderFilter, type: DataType): (string | number | boolean)[] {
  const parts = arity(f.op) === 'one' ? [f.value] : f.value.split(',')
  return parts
    .map((p) => p.trim())
    .filter((p) => p !== '')
    .map((p) => typedValue(p, type))
}

/** Whether a filter has what its operator needs. */
export function filterComplete(f: BuilderFilter, type: DataType): boolean {
  const n = filterValues(f, type).length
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
 * The API query for a state, or undefined while nothing is selected.
 * Incomplete filters are left out so a half-typed filter does not cause an error.
 */
export function toQuery(
  state: BuilderState,
  fields: ReadonlyMap<string, BuilderField>,
): SemanticQuery | undefined {
  if (state.measures.length === 0 && state.dimensions.length === 0) return undefined
  const query: SemanticQuery = {
    measures: state.measures,
    dimensions: state.dimensions.map((d) =>
      d.grain ? { field: d.field, grain: d.grain } : { field: d.field },
    ),
    limit: Math.min(Math.max(Math.trunc(state.limit) || 0, 1), MAX_LIMIT),
  }
  const filters = state.filters.flatMap((f) => {
    const field = fields.get(f.field)
    if (!field || !filterComplete(f, field.type)) return []
    const values = filterValues(f, field.type)
    return [{ field: f.field, op: f.op, ...(values.length > 0 ? { values } : {}) }]
  })
  if (filters.length > 0) query.filters = filters
  if (state.sort) {
    query.sort = [
      {
        field: state.sort.field,
        ...(state.sort.grain ? { grain: state.sort.grain } : {}),
        desc: state.sort.desc,
      },
    ]
  }
  return query
}

/** The builder state that produces `query`; filters become editable text. */
export function fromQuery(query: SemanticQuery | undefined): BuilderState {
  if (!query) return EMPTY_STATE
  const first = query.sort?.[0]
  return {
    measures: query.measures ?? [],
    dimensions: (query.dimensions ?? []).map((d) =>
      d.grain ? { field: d.field, grain: d.grain } : { field: d.field },
    ),
    filters: (query.filters ?? []).map((f) => ({
      id: crypto.randomUUID(),
      field: f.field,
      op: f.op,
      value: (f.values ?? []).map(String).join(', '),
    })),
    sort: first
      ? {
          field: first.field,
          ...(first.grain ? { grain: first.grain } : {}),
          desc: first.desc ?? false,
        }
      : undefined,
    limit: query.limit ?? EMPTY_STATE.limit,
  }
}

/**
 * Drilling into a value: fixes the first dimension to the clicked value and
 * groups by `next` instead.
 */
export function drillInto(
  state: BuilderState,
  value: string,
  next: BuilderDimension,
): BuilderState {
  const [first, ...rest] = state.dimensions
  if (!first) return state
  const filter: BuilderFilter = {
    id: crypto.randomUUID(),
    field: first.field,
    op: 'eq',
    value,
  }
  return {
    ...state,
    dimensions: [next, ...rest.filter((d) => d.field !== next.field)],
    filters: [...state.filters, filter],
    sort: undefined,
  }
}
