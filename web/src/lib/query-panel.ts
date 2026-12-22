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
  /**
   * The values are the result of another query of the document (ADR-0029):
   * stored as `in_query` / `not_in_query` for the operators `in` / `not_in`.
   * `values` is then unused. Only top-level filters may take it.
   */
  ofQuery?: QueryFilterSource
}

/** The query (and its result column, default the first) a filter takes its values from. */
export interface QueryFilterSource {
  query: string
  column?: string
}

/** The stored operators of a filter on the result of another query. */
export const QUERY_FILTER_OPS = ['in_query', 'not_in_query', 'cmp_query'] as const

/** Whether an operator can take its values (a list) from another query. */
export const takesQuerySource = (op: PanelOp): boolean => op === 'in' || op === 'not_in'

/** The comparisons with the single value of another query. */
export const COMPARE_OPS: readonly FilterOp[] = ['eq', 'neq', 'gt', 'gte', 'lt', 'lte']

/** Whether an operator can compare with the single value another query returns. */
export const takesQueryScalar = (op: PanelOp): boolean => COMPARE_OPS.includes(op)

/** How a filter uses another query: a list of values, or one value to compare with. */
export type QuerySourceMode = 'list' | 'compare'

/** A group of filters: all of them (`and`) or any of them (`or`) must match. */
export interface PanelGroup {
  id: string
  group: GroupMode
  children: PanelNode[]
}

export type GroupMode = 'and' | 'or'
export type PanelNode = PanelFilter | PanelGroup

export const isGroup = (n: PanelNode): n is PanelGroup => 'group' in n

/** The most levels of groups the compiler takes. */
export const MAX_GROUP_DEPTH = 3

type StoredFilter = NonNullable<SemanticQuery['filters']>[number]
type StoredNode = NonNullable<SemanticQuery['where']>

export type PanelState = Omit<BuilderState, 'filters'> & {
  /** The filters; the top level is an implicit "all of" group. */
  filters: PanelNode[]
  /** Return each distinct row once; applies to queries of dimensions only. */
  distinct?: boolean
}

export type PanelOp = FilterOp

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
export function panelOpsFor(type: DataType): PanelOp[] {
  return type === 'string' ? TEXT_OPS : type === 'boolean' ? BOOLEAN_OPS : ORDERED_OPS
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

export const panelArity = (op: PanelOp) => arity(op)

export const EMPTY_PANEL: PanelState = {
  measures: [],
  dimensions: [],
  filters: [],
  sort: undefined,
  limit: 1000,
}

function leafFromStored(f: {
  field?: string
  op: string
  values?: readonly unknown[]
}): PanelFilter {
  const prompt = (f as { prompt?: unknown }).prompt
  if (f.op === 'in_query' || f.op === 'not_in_query' || f.op === 'cmp_query') {
    const { query, column, cmp } = f as { query?: unknown; column?: unknown; cmp?: unknown }
    return {
      id: crypto.randomUUID(),
      field: f.field ?? '',
      op:
        f.op === 'cmp_query'
          ? cmp === 'ne'
            ? 'neq'
            : (COMPARE_OPS.find((o) => o === cmp) ?? 'eq')
          : f.op === 'in_query'
            ? 'in'
            : 'not_in',
      values: [],
      ofQuery: {
        query: typeof query === 'string' ? query : '',
        ...(typeof column === 'string' && column ? { column } : {}),
      },
    }
  }
  return {
    id: crypto.randomUUID(),
    field: f.field ?? '',
    op: f.op as FilterOp,
    values: (f.values ?? []).map(String),
    ...(typeof prompt === 'string' && prompt ? { prompt } : {}),
  }
}

function nodeFromStored(n: StoredNode, depth: number): PanelNode {
  if ((n.op === 'and' || n.op === 'or') && depth <= MAX_GROUP_DEPTH) {
    return {
      id: crypto.randomUUID(),
      group: n.op,
      children: (n.filters ?? []).map((k) => nodeFromStored(k, depth + 1)),
    }
  }
  return leafFromStored(n)
}

/** The panel state of a stored query; values of a filter keep their own text. */
export function fromPanelQuery(query: SemanticQuery | undefined): PanelState {
  const base = fromQuery(query)
  const filters: PanelNode[] = (query?.filters ?? []).map((f) => leafFromStored(f))
  const where = query?.where
  if (where && (where.op === 'and' || where.op === 'or')) {
    // An "all of" wrapper of groups is how several top-level groups are stored.
    const wrapper =
      where.op === 'and' && (where.filters ?? []).every((k) => k.op === 'and' || k.op === 'or')
    const nodes = wrapper
      ? (where.filters ?? []).map((k) => nodeFromStored(k, 1))
      : [nodeFromStored(where, 1)]
    filters.push(...nodes)
  }
  return { ...base, filters, ...(query?.distinct ? { distinct: true } : {}) }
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
  // The values come from another query when the document runs.
  if (f.ofQuery) {
    return (takesQuerySource(f.op) || takesQueryScalar(f.op)) && f.ofQuery.query !== ''
  }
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

/** The stored form of a complete filter, or undefined while it lacks what its operator needs. */
function storedLeaf(
  f: PanelFilter,
  fields: ReadonlyMap<string, BuilderField>,
): StoredFilter | undefined {
  const field = fields.get(f.field)
  if (!field || !panelFilterComplete(f, field.type)) return undefined
  if (f.prompt) return { field: f.field, op: f.op, prompt: f.prompt } as StoredFilter
  if (f.ofQuery) {
    const { query, column } = f.ofQuery
    if (takesQueryScalar(f.op)) {
      return {
        field: f.field,
        op: 'cmp_query',
        cmp: f.op === 'neq' ? 'ne' : f.op,
        query,
        ...(column ? { column } : {}),
      } as unknown as StoredFilter
    }
    return {
      field: f.field,
      op: f.op === 'not_in' ? 'not_in_query' : 'in_query',
      query,
      ...(column ? { column } : {}),
    } as unknown as StoredFilter
  }
  const values = typedValues(f, field.type)
  return { field: f.field, op: f.op, ...(values.length > 0 ? { values } : {}) }
}

/** The stored form of a group; empty groups and incomplete filters are left out. */
function storedGroup(
  g: PanelGroup,
  fields: ReadonlyMap<string, BuilderField>,
): StoredNode | undefined {
  const filters = g.children.flatMap((c) => {
    const n = isGroup(c) ? storedGroup(c, fields) : storedLeaf(c, fields)
    return n ? [n] : []
  })
  return filters.length > 0 ? { op: g.group, filters } : undefined
}

/**
 * The query to store: every complete filter, also while nothing is selected
 * yet. Half-typed filters are left out so they do not cause an error.
 * Top-level filters stay a flat `filters` list (so queries without groups are
 * stored as before); top-level groups go to `where`.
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
  const filters = state.filters.flatMap((n) => {
    const f = isGroup(n) ? undefined : storedLeaf(n, fields)
    return f ? [f] : []
  })
  const groups = state.filters.flatMap((n) => {
    const g = isGroup(n) ? storedGroup(n, fields) : undefined
    return g ? [g] : []
  })
  const out: SemanticQuery = { ...base }
  if (filters.length > 0) out.filters = filters
  if (groups.length === 1 && groups[0]) out.where = groups[0]
  else if (groups.length > 1) out.where = { op: 'and', filters: groups }
  // Measures group their rows already; the server refuses distinct with them.
  if (state.distinct && state.measures.length === 0) out.distinct = true
  return out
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

/** Groups by a measure's column instead of adding it up, or the other way round. */
export function switchRole(state: PanelState, ref: string): PanelState {
  if (state.measures.includes(ref)) {
    return {
      ...state,
      measures: state.measures.filter((m) => m !== ref),
      dimensions: [...state.dimensions, { field: ref }],
    }
  }
  if (!state.dimensions.some((d) => d.field === ref)) return state
  return {
    ...state,
    dimensions: state.dimensions.filter((d) => d.field !== ref),
    measures: [...state.measures, ref],
  }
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

/** A new, empty group: "any of" (`or`) or "all of" (`and`). */
export function newGroup(mode: GroupMode): PanelGroup {
  return { id: crypto.randomUUID(), group: mode, children: [] }
}

/** Applies `fn` to the node with `id`; `fn` returns the replacement, or undefined to remove it. */
export function mapNode(
  nodes: readonly PanelNode[],
  id: string,
  fn: (n: PanelNode) => PanelNode | undefined,
): PanelNode[] {
  return nodes.flatMap((n): PanelNode[] => {
    if (n.id === id) {
      const r = fn(n)
      return r ? [r] : []
    }
    return isGroup(n) ? [{ ...n, children: mapNode(n.children, id, fn) }] : [n]
  })
}

/** Finds a node anywhere in the tree. */
export function findNode(nodes: readonly PanelNode[], id: string): PanelNode | undefined {
  for (const n of nodes) {
    if (n.id === id) return n
    if (isGroup(n)) {
      const f = findNode(n.children, id)
      if (f) return f
    }
  }
  return undefined
}

/** Adds a node at the top level, or at the end of the group `into`. */
export function addNode(nodes: readonly PanelNode[], node: PanelNode, into?: string): PanelNode[] {
  if (!into) return [...nodes, node]
  return mapNode(nodes, into, (g) => (isGroup(g) ? { ...g, children: [...g.children, node] } : g))
}

/** Moves a filter into the group `into`, or to the top level. Groups stay where they are. */
export function moveFilter(
  nodes: readonly PanelNode[],
  id: string,
  into: string | undefined,
): PanelNode[] {
  const found = findNode(nodes, id)
  if (!found || isGroup(found)) return [...nodes]
  // Only a top-level filter may take its values from another query.
  const moving: PanelFilter = into && found.ofQuery ? omitQuery(found) : found
  return addNode(
    mapNode(nodes, id, () => undefined),
    moving,
    into,
  )
}

/** The filter with its values typed in again, not taken from a query. */
function omitQuery(f: PanelFilter): PanelFilter {
  return {
    id: f.id,
    field: f.field,
    op: f.op,
    values: [],
    ...(f.prompt ? { prompt: f.prompt } : {}),
  }
}

/** The filter's values come from the query `source`, or (undefined) from what is typed. */
export function withQuerySource(
  f: PanelFilter,
  source: QueryFilterSource | undefined,
  mode: QuerySourceMode = 'list',
): PanelFilter {
  if (!source) return omitQuery(f)
  const fits = mode === 'compare' ? takesQueryScalar(f.op) : takesQuerySource(f.op)
  return {
    id: f.id,
    field: f.field,
    op: fits ? f.op : mode === 'compare' ? 'eq' : 'in',
    values: [],
    ofQuery: source,
  }
}

/** The groups of the tree in reading order, with their depth (the first level is 1) and a number per mode. */
export interface GroupEntry {
  id: string
  mode: GroupMode
  depth: number
  /** 1-based position among the groups of the same mode, for labels such as "Any of 2". */
  n: number
}

export function groupEntries(nodes: readonly PanelNode[]): GroupEntry[] {
  const counts: Record<GroupMode, number> = { and: 0, or: 0 }
  const out: GroupEntry[] = []
  const walk = (list: readonly PanelNode[], depth: number) => {
    for (const n of list) {
      if (!isGroup(n)) continue
      counts[n.group] += 1
      out.push({ id: n.id, mode: n.group, depth, n: counts[n.group] })
      walk(n.children, depth + 1)
    }
  }
  walk(nodes, 1)
  return out
}

/** The id of the group each node sits in; top-level nodes are absent. */
export function parentIds(nodes: readonly PanelNode[]): Map<string, string> {
  const out = new Map<string, string>()
  const walk = (list: readonly PanelNode[], parent: string | undefined) => {
    for (const n of list) {
      if (parent) out.set(n.id, parent)
      if (isGroup(n)) walk(n.children, n.id)
    }
  }
  walk(nodes, undefined)
  return out
}

/** Every filter of the tree, groups unwrapped. */
export function leafFilters(nodes: readonly PanelNode[]): PanelFilter[] {
  return nodes.flatMap((n) => (isGroup(n) ? leafFilters(n.children) : [n]))
}

/** Changes the operator and fits the typed values to what it takes. */
export function withOp(f: PanelFilter, op: FilterOp, type: DataType): PanelFilter {
  // The same kind of use (a list, or one value to compare with) keeps the query.
  if (
    f.ofQuery &&
    takesQuerySource(op) === takesQuerySource(f.op) &&
    (takesQuerySource(op) || takesQueryScalar(op))
  ) {
    return { ...f, op }
  }
  if (f.ofQuery) return withOp(omitQuery(f), op, type)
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
