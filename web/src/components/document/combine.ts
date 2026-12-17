// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  addQuery,
  COMBINE_OPS,
  findQuery,
  MAX_QUERIES,
  parseQuery,
  type CombineOp,
  type CombineQuery,
  type DocumentDefinition,
  type StoredQuery,
} from './model'

/**
 * Combined queries (ADR-0029): the pure side. The server is the authority and
 * checks the same rules when the document is saved; this tells the author
 * early, and offers only operands that fit.
 */

/** Combinations nest at most this deep: a combination of combinations is 2. */
export const MAX_COMBINE_DEPTH = 2

/** A column a stored query returns, derived from its definition. */
export interface ColumnShape {
  name: string
  kind: 'dimension' | 'measure'
}

/** Why a combination is not valid; the key of `documents.combine.problem.<key>`. */
export type CombineProblem = 'missing' | 'sql' | 'empty' | 'cycle' | 'depth' | 'shape' | 'operation'

/**
 * The columns of a semantic query as the engine returns them: dimensions
 * (`field`, or `field__grain` for a time grain), then measures. A combination
 * returns those of its left operand.
 */
export function shapeOf(query: Record<string, unknown>): ColumnShape[] | undefined {
  if (query.kind === 'sql' || query.kind === 'combine' || query.sql !== undefined) return undefined
  const dims = (Array.isArray(query.dimensions) ? query.dimensions : []) as {
    field?: unknown
    grain?: unknown
  }[]
  const out: ColumnShape[] = []
  for (const d of dims) {
    if (typeof d.field !== 'string') continue
    out.push({
      name: typeof d.grain === 'string' && d.grain !== '' ? `${d.field}__${d.grain}` : d.field,
      kind: 'dimension',
    })
  }
  const measures = Array.isArray(query.measures) ? (query.measures as unknown[]) : []
  for (const m of measures) if (typeof m === 'string') out.push({ name: m, kind: 'measure' })
  return out
}

interface Resolved {
  shape: ColumnShape[]
  depth: number
}

/**
 * Resolves a query of the document: its columns and nesting depth, or why it
 * cannot be an operand or a combination. `path` holds the combinations being
 * resolved, to find cycles.
 */
function resolve(
  d: DocumentDefinition,
  id: string,
  path: readonly string[],
): Resolved | CombineProblem {
  const stored = findQuery(d, id)
  if (!stored) return 'missing'
  const q = parseQuery(stored.query)
  if (!q) return 'sql'
  if (q.kind !== 'combine') {
    const shape = shapeOf(stored.query)
    if (!shape) return 'sql'
    return shape.length === 0 ? 'empty' : { shape, depth: 0 }
  }
  if (path.includes(id)) return 'cycle'
  if (!COMBINE_OPS.includes(q.op)) return 'operation'
  const next = [...path, id]
  const sides = [q.left, q.right].map((side) => resolve(d, side, next))
  for (const side of sides) if (typeof side === 'string') return side
  const [l, r] = sides as [Resolved, Resolved]
  const depth = Math.max(l.depth, r.depth) + 1
  if (depth > MAX_COMBINE_DEPTH) return 'depth'
  if (!sameShape(l.shape, r.shape)) return 'shape'
  return { shape: l.shape, depth }
}

export function sameShape(a: readonly ColumnShape[], b: readonly ColumnShape[]): boolean {
  if (a.length !== b.length) return false
  return a.every((c, i) => {
    const o = b.at(i)
    return o?.name === c.name && o.kind === c.kind
  })
}

/** The first problem of the combined query `id`, or undefined when it is valid. */
export function combineProblem(d: DocumentDefinition, id: string): CombineProblem | undefined {
  const r = resolve(d, id, [])
  return typeof r === 'string' ? r : undefined
}

/** The columns a query returns, derived from its definition; undefined for SQL or a broken combination. */
export function columnsOf(d: DocumentDefinition, id: string): ColumnShape[] | undefined {
  const r = resolve(d, id, [])
  return typeof r === 'string' ? undefined : r.shape
}

/** Ids of the combined queries of the document that are not valid (as the server would refuse them). */
export function brokenCombinations(d: DocumentDefinition): string[] {
  return d.queries
    .filter((q) => parseQuery(q.query)?.kind === 'combine' && combineProblem(d, q.id) !== undefined)
    .map((q) => q.id)
}

/** Whether the query `id` is (or contains) a combination that has `target` as an operand. */
function dependsOn(
  d: DocumentDefinition,
  id: string,
  target: string,
  seen: string[] = [],
): boolean {
  if (id === target) return true
  if (seen.includes(id)) return false
  const q = parseQuery(findQuery(d, id)?.query ?? {})
  return (
    q?.kind === 'combine' &&
    [q.left, q.right].some((side) => dependsOn(d, side, target, [...seen, id]))
  )
}

/**
 * The queries that can be an operand of a combination (not SQL, not the
 * combination itself or a query that uses it, and within the depth limit),
 * with their columns. `selfId` is the combination being edited, if any.
 */
export function operandChoices(
  d: DocumentDefinition,
  selfId?: string,
): { query: StoredQuery; shape: ColumnShape[] }[] {
  return d.queries.flatMap((query) => {
    if (selfId && dependsOn(d, query.id, selfId)) return []
    const r = resolve(d, query.id, [])
    if (typeof r === 'string' || r.depth >= MAX_COMBINE_DEPTH) return []
    return [{ query, shape: r.shape }]
  })
}

/** The operands that fit `leftId` as a partner: the same columns, in the same order. */
export function partnersOf(
  d: DocumentDefinition,
  leftId: string,
  selfId?: string,
): { query: StoredQuery; shape: ColumnShape[] }[] {
  const left = columnsOf(d, leftId)
  if (!left) return []
  return operandChoices(d, selfId).filter((c) => sameShape(c.shape, left))
}

/** Whether the document has two queries that could be combined. */
export function canCombine(d: DocumentDefinition): boolean {
  if (d.queries.length >= MAX_QUERIES) return false
  return suggestOperands(d) !== undefined
}

/** The default operand pair: the first query that has a partner, and its first partner. */
export function suggestOperands(
  d: DocumentDefinition,
): { left: string; right: string } | undefined {
  for (const c of operandChoices(d)) {
    const partner = partnersOf(d, c.query.id).find((p) => p.query.id !== c.query.id)
    if (partner) return { left: c.query.id, right: partner.query.id }
  }
  return undefined
}

/** Adds a combined query. Returns the document unchanged when it is not valid. */
export function addCombination(
  d: DocumentDefinition,
  name: string,
  c: { op: CombineOp; left: string; right: string },
): { definition: DocumentDefinition; id?: string } {
  const query: CombineQuery = { kind: 'combine', op: c.op, left: c.left, right: c.right }
  const r = addQuery(d, name, query)
  if (!r.id || combineProblem(r.definition, r.id) !== undefined) return { definition: d }
  return r
}

/**
 * The query that stands for a combination when asking what its operands use
 * (prompts, page filters): the server runs each operand with the same answers.
 * Returns other queries as they are. Operands are read with `lookup` (the saved
 * queries, since that is what the server runs).
 */
export function effectiveQuery(
  query: Record<string, unknown>,
  lookup: (id: string) => Record<string, unknown> | undefined,
  depth = 0,
): Record<string, unknown> {
  if (query.kind !== 'combine' || depth > MAX_COMBINE_DEPTH) return query
  const sides = [query.left, query.right].map((id) => {
    const q = typeof id === 'string' ? lookup(id) : undefined
    return q ? effectiveQuery(q, lookup, depth + 1) : {}
  })
  const list = (key: string) =>
    sides.flatMap((s) => (Array.isArray(s[key]) ? (s[key] as unknown[]) : []))
  const wheres = sides.flatMap((s) => (s.where && typeof s.where === 'object' ? [s.where] : []))
  return {
    kind: 'semantic',
    measures: [...new Set(list('measures') as string[])],
    dimensions: list('dimensions'),
    filters: [...list('filters'), ...wheres],
  }
}
