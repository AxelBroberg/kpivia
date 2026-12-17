// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Merged dimensions (ADR-0029): one dimension that joins the results of two
 * or more queries, so that a block can show a merged dimension next to
 * measures of different queries. Everything here is pure.
 *
 * A block's data assignment stores strings. A plain string is a result column
 * of the block's own query (`block.queryId`, the primary query). Two prefixed
 * forms reach further: `m:<name>` is a merged dimension and
 * `q:<queryId>:<column>` a column of another query. The Go validator checks
 * that the names they refer to exist.
 *
 * Joining. The involved queries are joined client-side on the merged
 * dimension values (a full outer join). Values are compared normalised: text
 * trimmed and case-folded, numbers by value, dates by their calendar day.
 * Rows come in the first appearance order of the first query, then the keys
 * only later queries have. A measure missing for a key is null. When a query
 * has several rows for one key (it has more dimensions than the merged one),
 * its measures are summed per key and its other values are the first row's;
 * a query with one row per key is used as returned. A block that involves only
 * one query is never aggregated.
 */

import { isMeasure, toNumber } from '@/viz/result'
import type { Cell, ColumnType, QueryResult, ResultColumn } from '@/viz/types'

import type { Classify } from './slots'

export interface MergeKey {
  name: string
  fields: { queryId: string; field: string }[]
}

export const MAX_MERGE_KEYS = 20
/** Rows read from one query, and rows kept of the joined result. */
export const MAX_QUERY_ROWS = 10_000

const MERGED = 'm:'
const OTHER = 'q:'

export type ItemRef =
  { kind: 'merged'; name: string } | { kind: 'field'; queryId: string | undefined; field: string }

export const mergedItem = (name: string) => `${MERGED}${name}`
export const queryItem = (queryId: string, field: string) => `${OTHER}${queryId}:${field}`
export const isMergedItem = (item: string) => item.startsWith(MERGED)

/** What an assignment item stands for; a plain item belongs to `primary`. */
export function parseItem(item: string, primary: string | undefined): ItemRef {
  if (item.startsWith(MERGED)) return { kind: 'merged', name: item.slice(MERGED.length) }
  if (item.startsWith(OTHER)) {
    const rest = item.slice(OTHER.length)
    const at = rest.indexOf(':')
    if (at > 0) return { kind: 'field', queryId: rest.slice(0, at), field: rest.slice(at + 1) }
  }
  return { kind: 'field', queryId: primary, field: item }
}

/** The assignment item of a column of a query on a block whose primary query is `primary`. */
export const itemFor = (primary: string | undefined, queryId: string, field: string) =>
  primary === undefined || primary === queryId ? field : queryItem(queryId, field)

export const findKey = (keys: readonly MergeKey[] | undefined, name: string) =>
  keys?.find((k) => k.name === name)

/** The column of a query that a merged dimension reads, if the query is merged on it. */
export const fieldIn = (key: MergeKey | undefined, queryId: string) =>
  key?.fields.find((f) => f.queryId === queryId)?.field

/** Says dimension or measure for items too: a merged dimension is a dimension. */
export function withItems(raw: Classify): Classify {
  return (q, f) => {
    // A calculated column (variable) is a number unless it says otherwise.
    if (f.startsWith('v:')) return 'measure'
    const ref = parseItem(f, q)
    if (ref.kind === 'merged') return 'dimension'
    return raw(ref.queryId ?? q, ref.field)
  }
}

/**
 * The queries a block runs, the primary one first: those of its plain and
 * `q:` items. A block with only merged dimensions runs the first query its
 * first merged dimension reads (the primary one when it is merged).
 */
export function involvedQueries(
  items: readonly string[],
  primary: string | undefined,
  keys: readonly MergeKey[] | undefined,
): string[] {
  const ids: string[] = []
  const add = (id: string | undefined) => {
    if (id !== undefined && !ids.includes(id)) ids.push(id)
  }
  for (const it of items) {
    const ref = parseItem(it, primary)
    if (ref.kind === 'field') add(ref.queryId)
  }
  if (ids.length === 0) {
    const first = items.map((i) => parseItem(i, primary)).find((r) => r.kind === 'merged')
    if (first) {
      const key = findKey(keys, first.name)
      add(key?.fields.some((f) => f.queryId === primary) ? primary : key?.fields[0]?.queryId)
    }
  }
  if (primary !== undefined && ids.includes(primary)) {
    return [primary, ...ids.filter((i) => i !== primary)]
  }
  return ids
}

/** Whether a block's items need the join (a merged dimension, or a column of another query). */
export const needsJoin = (items: readonly string[], primary: string | undefined) =>
  items.some((it) => {
    const ref = parseItem(it, primary)
    return ref.kind === 'merged' || ref.queryId !== primary
  })

type Group = 'text' | 'number' | 'date' | 'boolean' | 'other'

/** Types that can be merged with each other. */
export function typeGroup(t: ColumnType): Group {
  switch (t) {
    case 'string':
      return 'text'
    case 'integer':
    case 'decimal':
    case 'float':
      return 'number'
    case 'date':
    case 'timestamp':
      return 'date'
    case 'boolean':
      return 'boolean'
    default:
      return 'other'
  }
}

const DAY = /^\d{4}-\d{2}-\d{2}/

/** A value as it is compared when joining. */
export function normalise(cell: Cell, group: Group): string {
  if (cell === null) return '\u0000'
  if (group === 'number') {
    const n = toNumber(cell)
    if (n !== null) return String(n)
  }
  const s = String(cell).trim()
  if (group === 'date' && DAY.test(s)) return s.slice(0, 10)
  return s.toLowerCase()
}

const groupOf = (r: QueryResult, column: string): Group => {
  const c = r.columns.find((x) => x.name === column)
  return c ? typeGroup(c.type) : 'other'
}

/** The rows of a result where a column equals a value when both are normalised. */
export function filterNormalised(result: QueryResult, column: string, value: Cell): QueryResult {
  const i = result.columns.findIndex((c) => c.name === column)
  if (i < 0) return result
  const group = groupOf(result, column)
  const want = normalise(value, group)
  const col = result.data[i] ?? []
  const rows: number[] = []
  for (let r = 0; r < result.rowCount; r++) {
    if (normalise(col[r] ?? null, group) === want) rows.push(r)
  }
  return {
    ...result,
    data: result.data.map((c) => rows.map((r) => c[r] ?? null)),
    rowCount: rows.length,
  }
}

/**
 * The column of a query that a section on `dimension` filters: a merged
 * dimension reads its mapped field (none: the query is not filtered); a plain
 * dimension of the section's query is mapped to other queries through the
 * merged dimension that includes it.
 */
export function sectionColumn(
  keys: readonly MergeKey[] | undefined,
  section: { dimension: string; queryId?: string },
  queryId: string,
): string | undefined {
  const ref = parseItem(section.dimension, section.queryId)
  if (ref.kind === 'merged') return fieldIn(findKey(keys, ref.name), queryId)
  if (ref.queryId === queryId || ref.queryId === undefined) return ref.field
  const key = keys?.find((k) =>
    k.fields.some((f) => f.queryId === ref.queryId && f.field === ref.field),
  )
  return fieldIn(key, queryId)
}

/** The distinct values of a merged dimension across queries, in first appearance order. */
export function mergedValues(
  key: MergeKey,
  results: ReadonlyMap<string, QueryResult | undefined>,
): { values: Cell[]; column: ResultColumn | undefined } {
  const seen = new Set<string>()
  const values: Cell[] = []
  let column: ResultColumn | undefined
  for (const f of key.fields) {
    const r = results.get(f.queryId)
    const i = r?.columns.findIndex((c) => c.name === f.field) ?? -1
    if (!r || i < 0) continue
    column ??= r.columns[i]
    const group = typeGroup(r.columns[i]?.type ?? 'unknown')
    for (const v of (r.data[i] ?? []).slice(0, MAX_QUERY_ROWS)) {
      const n = normalise(v, group)
      if (!seen.has(n)) {
        seen.add(n)
        values.push(v)
      }
    }
  }
  return { values, column }
}

/** One input of the join: a query's result and what the block calls it. */
export interface JoinSource {
  queryId: string
  name: string
  result: QueryResult
}

interface Spec {
  item: string
  ref: ItemRef
}

/** The label of an object of another query: its own, with the query name when that would repeat. */
function labelFor(c: ResultColumn, queryName: string, taken: Set<string>) {
  const own = c.label ?? c.name
  return taken.has(own) ? `${own} (${queryName})` : own
}

/**
 * Joins the results of the involved queries into one result whose columns are
 * the given assignment items (named by the item). See the file comment.
 */
export function joinResults(args: {
  items: readonly string[]
  primary: string | undefined
  keys: readonly MergeKey[] | undefined
  sources: readonly JoinSource[]
  /** Called with a section's filter for each source, if any. */
  filter?: (queryId: string, result: QueryResult) => QueryResult
}): QueryResult {
  const { primary, keys, sources } = args
  const specs: Spec[] = [...new Set(args.items)].map((item) => ({
    item,
    ref: parseItem(item, primary),
  }))
  const byQuery = new Map(sources.map((s) => [s.queryId, s]))
  const order = sources.map((s) => s.queryId)
  let truncated = false
  const prepared = new Map<string, QueryResult>()
  for (const s of sources) {
    let r = args.filter ? args.filter(s.queryId, s.result) : s.result
    if (r.rowCount > MAX_QUERY_ROWS) {
      truncated = true
      r = {
        ...r,
        data: r.data.map((c) => c.slice(0, MAX_QUERY_ROWS)),
        rowCount: MAX_QUERY_ROWS,
      }
    }
    truncated ||= r.truncated
    prepared.set(s.queryId, r)
  }
  const mergedSpecs = specs.filter((s) => s.ref.kind === 'merged')
  const single = sources.length === 1

  // Key columns of each source: one per merged dimension of the block. A source that is
  // not merged on all of them has no key and contributes no rows.
  const keyCols = (queryId: string) => {
    const r = prepared.get(queryId)
    if (!r) return undefined
    const cols: { data: Cell[]; group: Group }[] = []
    for (const m of mergedSpecs) {
      if (m.ref.kind !== 'merged') continue
      const f = fieldIn(findKey(keys, m.ref.name), queryId)
      const i = f === undefined ? -1 : r.columns.findIndex((c) => c.name === f)
      if (i < 0) return undefined
      cols.push({ data: r.data[i] ?? [], group: typeGroup(r.columns[i]?.type ?? 'unknown') })
    }
    return cols
  }

  // The output rows: for each key, the row of each source (or several, to be summed).
  const rows: { key: Cell[]; from: Map<string, number[]> }[] = []
  if (single || mergedSpecs.length === 0) {
    // One query, or no merged dimension to join on: the first query's rows, as returned.
    const q = order[0]
    const n = q === undefined ? 0 : (prepared.get(q)?.rowCount ?? 0)
    const kc = q === undefined ? undefined : keyCols(q)
    for (let r = 0; r < n; r++) {
      rows.push({
        key: kc?.map((c) => c.data[r] ?? null) ?? [],
        from: new Map(q === undefined ? [] : [[q, [r]]]),
      })
    }
  } else {
    const index = new Map<string, number>()
    for (const q of order) {
      const r = prepared.get(q)
      const kc = keyCols(q)
      if (!r || !kc) continue
      for (let i = 0; i < r.rowCount; i++) {
        const raw = kc.map((c) => c.data[i] ?? null)
        const id = kc.map((c, ci) => normalise(raw[ci] ?? null, c.group)).join('\u0001')
        let at = index.get(id)
        if (at === undefined) {
          if (rows.length >= MAX_QUERY_ROWS) {
            truncated = true
            continue
          }
          at = rows.length
          index.set(id, at)
          rows.push({ key: raw, from: new Map() })
        }
        const list = rows[at]?.from.get(q)
        if (list) list.push(i)
        else rows[at]?.from.set(q, [i])
      }
    }
  }

  const columns: ResultColumn[] = []
  const data: Cell[][] = []
  const labels = new Set<string>()
  let mergedIndex = 0
  for (const { item, ref } of specs) {
    if (ref.kind === 'merged') {
      const key = findKey(keys, ref.name)
      const col = mergedIndex++
      const model = key?.fields
        .map((f) => {
          const r = prepared.get(f.queryId)
          return r?.columns.find((c) => c.name === f.field)
        })
        .find((c) => c !== undefined)
      columns.push({
        name: item,
        label: ref.name,
        type: model?.type ?? 'string',
        semantic: { role: 'dimension' },
      })
      labels.add(ref.name)
      data.push(rows.map((r) => r.key[col] ?? null))
      continue
    }
    const src = ref.queryId === undefined ? undefined : byQuery.get(ref.queryId)
    const r = ref.queryId === undefined ? undefined : prepared.get(ref.queryId)
    const i = r?.columns.findIndex((c) => c.name === ref.field) ?? -1
    const source = r?.columns[i]
    if (!src || !r || !source) {
      columns.push({ name: item, label: ref.field, type: 'unknown' })
      data.push(rows.map(() => null))
      continue
    }
    const label =
      ref.queryId === primary ? (source.label ?? source.name) : labelFor(source, src.name, labels)
    labels.add(label)
    columns.push({ ...source, name: item, label })
    const values = r.data[i] ?? []
    const sum = isMeasure(source)
    data.push(
      rows.map((row) => {
        const at = row.from.get(src.queryId)
        if (!at || at.length === 0) return null
        if (at.length === 1 || !sum) return values[at[0] ?? 0] ?? null
        let total = 0
        let any = false
        for (const x of at) {
          const n = toNumber(values[x] ?? null)
          if (n !== null) {
            total += n
            any = true
          }
        }
        return any ? total : null
      }),
    )
  }
  return { columns, data, rowCount: rows.length, truncated }
}

/** A dimension of a query, as the merge editor lists it. */
export interface MergeDimension {
  name: string
  label: string
  type: ColumnType
}

export interface MergeQuery {
  id: string
  name: string
  dimensions: readonly MergeDimension[]
}

const norm = (s: string) => s.trim().toLowerCase()

/** The part of a column name after the model: `orders.region__month` is `region`. */
const baseName = (name: string) => norm(name.split('.').pop()?.split('__')[0] ?? name)

/** Whether a field already belongs to a merged dimension. */
export const isMerged = (keys: readonly MergeKey[] | undefined, queryId: string, field: string) =>
  (keys ?? []).some((k) => k.fields.some((f) => f.queryId === queryId && f.field === field))

/**
 * Same-named dimensions of different queries (and of the same data type) that
 * no merged dimension joins yet, one suggestion per name.
 */
export function suggestMerges(
  queries: readonly MergeQuery[],
  keys: readonly MergeKey[] | undefined,
): MergeKey[] {
  const used = new Set((keys ?? []).map((k) => norm(k.name)))
  const byName = new Map<string, { queryId: string; d: MergeDimension }[]>()
  for (const q of queries) {
    const seen = new Set<string>()
    for (const d of q.dimensions) {
      const id = baseName(d.name)
      if (seen.has(id) || isMerged(keys, q.id, d.name)) continue
      seen.add(id)
      const list = byName.get(id) ?? []
      list.push({ queryId: q.id, d })
      byName.set(id, list)
    }
  }
  const out: MergeKey[] = []
  for (const list of byName.values()) {
    // Fields of the biggest group of one data type.
    const groups = new Map<Group, typeof list>()
    for (const e of list) {
      const g = typeGroup(e.d.type)
      groups.set(g, [...(groups.get(g) ?? []), e])
    }
    const best = [...groups.values()].sort((a, b) => b.length - a.length)[0]
    const first = best?.[0]
    if (!best || !first || best.length < 2) continue
    const name = first.d.label
    if (used.has(norm(name))) continue
    used.add(norm(name))
    out.push({ name, fields: best.map((e) => ({ queryId: e.queryId, field: e.d.name })) })
  }
  return out.slice(0, Math.max(0, MAX_MERGE_KEYS - (keys?.length ?? 0)))
}

/** The result column names of a stored semantic query's dimensions; undefined for a SQL query (known only when it runs). */
export function semanticDimensions(query: Record<string, unknown>): Set<string> | undefined {
  if (query.kind === 'sql' || query.kind === 'combine' || query.sql !== undefined) return undefined
  const dims = Array.isArray(query.dimensions) ? (query.dimensions as unknown[]) : []
  const out = new Set<string>()
  for (const d of dims) {
    if (typeof d !== 'object' || d === null) continue
    const { field, grain } = d as { field?: unknown; grain?: unknown }
    if (typeof field !== 'string') continue
    out.add(typeof grain === 'string' && grain !== '' ? `${field}__${grain}` : field)
  }
  return out
}

/**
 * The merged dimensions that are still valid after queries changed: fields of
 * a removed query or of a column a semantic query no longer has are dropped,
 * and so is a merged dimension left with fields of fewer than two queries.
 */
export function pruneKeys(
  keys: readonly MergeKey[],
  queries: readonly { id: string; query: Record<string, unknown> }[],
): MergeKey[] {
  const dims = new Map(queries.map((q) => [q.id, semanticDimensions(q.query)]))
  return keys
    .map((k) => ({
      ...k,
      fields: k.fields.filter(
        (f) => dims.has(f.queryId) && (dims.get(f.queryId)?.has(f.field) ?? true),
      ),
    }))
    .filter((k) => new Set(k.fields.map((f) => f.queryId)).size >= 2)
}
