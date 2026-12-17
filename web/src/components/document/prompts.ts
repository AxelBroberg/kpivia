// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Prompts (ADR-0029): questions asked of the viewer when a document opens and
 * when it is refreshed, used as the value of a query filter. The definition
 * only holds the question; answers live in session state (and optionally the
 * URL as `?p.<id>=`) and are never stored. The shapes and limits mirror the Go
 * validator in internal/content/document_prompts.go.
 */

import type { DataType } from '@/api/semantic'

import type { DocumentDefinition, Result, SqlVariable } from './model'
import { nextId } from './model'

export const MAX_PROMPTS = 20
export const MAX_PROMPT_VALUES = 1000
export const MAX_PROMPT_TEXT = 1000
export const MAX_PROMPT_LABEL = 200

export type PromptType = 'text' | 'number' | 'date' | 'boolean'
export type PromptValue = string | number | boolean

export type PromptSource =
  | { kind: 'static'; items: { value: PromptValue; label?: string }[] }
  | { kind: 'query'; queryId: string; column: string }
  | { kind: 'field'; model: string; field: string }

export interface DocumentPrompt {
  id: string
  label: string
  type: PromptType
  multi?: boolean
  optional?: boolean
  /** One value, or a list for a multi prompt. */
  default?: PromptValue | PromptValue[]
  /** Where the choices of a list-of-values prompt come from; absent means free entry. */
  values?: PromptSource
  /**
   * Cascading: the one prompt whose answer narrows this prompt's list of
   * values. Both list a field of the same model (see `eligibleParents`).
   */
  dependsOn?: string
}

/** The viewer's answers by prompt id; a missing or empty entry means skipped. */
export type Answers = Record<string, PromptValue[]>

export const PROMPT_TYPES: readonly PromptType[] = ['text', 'number', 'date', 'boolean']

/** Filter operators that take a list: they need a multi prompt (and the others a single one). */
export const promptOpTakesList = (op: string) => op === 'in' || op === 'not_in' || op === 'between'

/** The prompt type that fits a field of a semantic model. */
export function promptTypeOf(type: DataType): PromptType {
  switch (type) {
    case 'integer':
    case 'decimal':
    case 'float':
      return 'number'
    case 'date':
    case 'timestamp':
    case 'timestamptz':
      return 'date'
    case 'boolean':
      return 'boolean'
    default:
      return 'text'
  }
}

export const promptsOf = (d: DocumentDefinition): DocumentPrompt[] => d.prompts ?? []

/** Typed value from what was typed; undefined when it is not a value of the type. */
export function parseValue(type: PromptType, text: string): PromptValue | undefined {
  const v = text.trim()
  switch (type) {
    case 'number': {
      if (v === '') return undefined
      const n = Number(v)
      return Number.isFinite(n) ? n : undefined
    }
    case 'boolean':
      return v === 'true' ? true : v === 'false' ? false : undefined
    case 'date':
      return /^\d{4}-\d{2}-\d{2}$/.test(v) && !Number.isNaN(Date.parse(v)) ? v : undefined
    default:
      return text === '' || text.length > MAX_PROMPT_TEXT ? undefined : text
  }
}

/** The answers a prompt starts with: its default, or nothing. */
export function defaultAnswers(prompts: readonly DocumentPrompt[]): Answers {
  const out: Answers = {}
  for (const p of prompts) {
    const d = p.default
    if (d === undefined) continue
    const list = (Array.isArray(d) ? d : [d]).slice(0, p.multi ? MAX_PROMPT_VALUES : 1)
    if (list.length > 0) out[p.id] = list
  }
  return out
}

/** Answers given in the URL as `p.<id>=value` (repeat the key for several values). */
export function answersFromSearch(
  prompts: readonly DocumentPrompt[],
  search: URLSearchParams,
): Answers {
  const out: Answers = {}
  for (const p of prompts) {
    const raw = search.getAll(`p.${p.id}`)
    const vals = raw
      .map((r) => parseValue(p.type, r))
      .filter((v): v is PromptValue => v !== undefined)
      .slice(0, p.multi ? MAX_PROMPT_VALUES : 1)
    if (vals.length > 0) out[p.id] = vals
  }
  return out
}

/** The URL entries that carry the answers, for sharing a link with values filled in. */
export function answersToSearch(
  prompts: readonly DocumentPrompt[],
  answers: Answers,
): [string, string][] {
  return prompts.flatMap((p) =>
    (answers[p.id] ?? []).map((v): [string, string] => [`p.${p.id}`, String(v)]),
  )
}

type FieldSource = Extract<PromptSource, { kind: 'field' }>

const fieldSource = (p: DocumentPrompt | undefined): FieldSource | undefined =>
  p?.values?.kind === 'field' && p.values.model !== '' && p.values.field !== ''
    ? p.values
    : undefined

/** Whether `id` is reached by following `dependsOn` upwards from `from`. */
function dependsThrough(prompts: readonly DocumentPrompt[], from: string, id: string): boolean {
  const byId = new Map(prompts.map((p) => [p.id, p]))
  const seen = new Set<string>()
  for (let cur = byId.get(from); cur && !seen.has(cur.id); cur = byId.get(cur.dependsOn ?? '')) {
    if (cur.id === id) return true
    seen.add(cur.id)
  }
  return false
}

/**
 * The prompts `prompt` may depend on: other prompts that list a field of the
 * same model as its own list, and that do not already depend on it. This
 * mirrors the Go validator (internal/content/document_prompts.go).
 */
export function eligibleParents(
  prompts: readonly DocumentPrompt[],
  prompt: DocumentPrompt,
): DocumentPrompt[] {
  const own = fieldSource(prompt)
  if (!own) return []
  return prompts.filter(
    (p) =>
      p.id !== prompt.id &&
      fieldSource(p)?.model === own.model &&
      !dependsThrough(prompts, p.id, prompt.id),
  )
}

/** Drops each `dependsOn` that the validator would reject (unknown parent, other model, cycle). */
export function normalizeDependencies(prompts: DocumentPrompt[]): DocumentPrompt[] {
  return prompts.map((p) => {
    if (p.dependsOn === undefined) return p
    const parent = prompts.find((x) => x.id === p.dependsOn)
    const ok = parent !== undefined && eligibleParents(prompts, p).some((x) => x.id === parent.id)
    return ok ? p : without(p, 'dependsOn')
  })
}

/**
 * The semantic filter that narrows the list of values of a cascading prompt
 * to the parent's answer: equality for one value, `in` for several, on the
 * parent's field. It is an ordinary typed filter of the semantic query, so
 * the server binds the values and applies the viewer's row policies. Without
 * a parent, or without a usable answer of it, the list is not narrowed.
 */
export function cascadeFilter(
  prompt: DocumentPrompt,
  prompts: readonly DocumentPrompt[],
  parentAnswer: readonly PromptValue[] | undefined,
): { field: string; op: 'eq' | 'in'; values: PromptValue[] } | undefined {
  if (!prompt.dependsOn || !fieldSource(prompt)) return undefined
  const parent = prompts.find((p) => p.id === prompt.dependsOn)
  const source = fieldSource(parent)
  if (!parent || !source || !answerFits(parent, parentAnswer) || !parentAnswer) return undefined
  return {
    field: `${source.model}.${source.field}`,
    op: parent.multi ? 'in' : 'eq',
    values: [...parentAnswer],
  }
}

/** The answer without values the (re)loaded list of values no longer offers. */
export function pruneAnswer(
  values: readonly PromptValue[],
  offered: readonly PromptValue[],
): PromptValue[] {
  const ok = new Set(offered)
  return values.filter((v) => ok.has(v))
}

/** Whether answers fit a prompt: a value of its type, one when single, 1 to 1000 when multi. */
export function answerFits(p: DocumentPrompt, values: readonly PromptValue[] | undefined): boolean {
  if (!values || values.length === 0) return false
  if (values.length > (p.multi ? MAX_PROMPT_VALUES : 1)) return false
  return values.every((v) => {
    switch (p.type) {
      case 'number':
        return typeof v === 'number' && Number.isFinite(v)
      case 'boolean':
        return typeof v === 'boolean'
      case 'date':
        return typeof v === 'string' && parseValue('date', v) !== undefined
      default:
        return typeof v === 'string' && v.length <= MAX_PROMPT_TEXT
    }
  })
}

/** Required prompts (of `ids`, default all) that have no usable answer. */
export function unanswered(
  prompts: readonly DocumentPrompt[],
  answers: Answers,
  ids?: ReadonlySet<string>,
): DocumentPrompt[] {
  return prompts.filter(
    (p) => !p.optional && (!ids || ids.has(p.id)) && !answerFits(p, answers[p.id]),
  )
}

interface FilterLike {
  field?: unknown
  op?: unknown
  prompt?: unknown
  values?: unknown
  /** Members of a group (op "and" or "or"). */
  filters?: unknown
}

/** A copy of `o` without one key. */
const without = <T extends object>(o: T, key: string): T =>
  Object.fromEntries(Object.entries(o).filter(([k]) => k !== key)) as T

const isGroupLike = (f: FilterLike) => f.op === 'and' || f.op === 'or'
const membersOf = (f: FilterLike): FilterLike[] =>
  Array.isArray(f.filters) ? (f.filters as FilterLike[]) : []

const filtersOf = (query: Record<string, unknown>): FilterLike[] =>
  Array.isArray(query.filters) ? (query.filters as FilterLike[]) : []

/** The stored filter tree: the flat list, then the `where` group. */
const rootsOf = (query: Record<string, unknown>): FilterLike[] => [
  ...filtersOf(query),
  ...(query.where && typeof query.where === 'object' ? [query.where as FilterLike] : []),
]

function promptsInTree(list: readonly FilterLike[], into: Set<string>, depth = 0) {
  if (depth > 8) return
  for (const f of list) {
    if (isGroupLike(f)) promptsInTree(membersOf(f), into, depth + 1)
    else if (typeof f.prompt === 'string' && f.prompt) into.add(f.prompt)
  }
}

/** The prompts that the filters of a stored query name, in groups too. */
export function queryPromptIds(query: Record<string, unknown>): Set<string> {
  const ids = new Set<string>()
  if (query.kind === 'sql') {
    // A statement asks a prompt through its variables.
    for (const v of sqlVariablesOf(query)) if (v.prompt) ids.add(v.prompt)
  } else promptsInTree(rootsOf(query), ids)
  return ids
}

/** The variables a stored SQL query declares. */
export function sqlVariablesOf(query: Record<string, unknown>): SqlVariable[] {
  return Array.isArray(query.variables) ? (query.variables as SqlVariable[]) : []
}

/**
 * The query with its prompt filters turned into ordinary ones on the answers.
 * A filter whose prompt has no usable answer is dropped, and a group left
 * without filters goes with them. The server does the same for stored
 * queries; this is for edited queries that run ad hoc.
 */
export function applyPrompts<Q extends Record<string, unknown>>(
  query: Q,
  prompts: readonly DocumentPrompt[],
  answers: Answers,
): Q {
  if (query.kind === 'sql' || queryPromptIds(query).size === 0) return query
  const byId = new Map(prompts.map((p) => [p.id, p]))
  const apply = (list: readonly FilterLike[], depth: number): FilterLike[] =>
    list.flatMap((f): FilterLike[] => {
      if (isGroupLike(f)) {
        const members = depth > 8 ? [] : apply(membersOf(f), depth + 1)
        return members.length > 0 ? [{ op: f.op, filters: members }] : []
      }
      if (typeof f.prompt !== 'string' || !f.prompt) return [f]
      const p = byId.get(f.prompt)
      const values = answers[f.prompt]
      if (!p || !answerFits(p, values)) return []
      return [{ field: f.field, op: f.op, values }]
    })
  const filters = apply(filtersOf(query), 1)
  const where =
    query.where && typeof query.where === 'object' ? apply([query.where], 1)[0] : undefined
  const rest = without(without(query, 'filters'), 'where')
  return {
    ...rest,
    ...(filters.length > 0 ? { filters } : {}),
    ...(where ? { where } : {}),
  }
}

/** What to send to the run endpoint for a stored query: its prompts that have an answer. */
export function promptPayload(
  query: Record<string, unknown>,
  prompts: readonly DocumentPrompt[],
  answers: Answers,
): { id: string; values: PromptValue[] }[] {
  const ids = queryPromptIds(query)
  return prompts.flatMap((p) => {
    const values = answers[p.id]
    return ids.has(p.id) && answerFits(p, values) && values ? [{ id: p.id, values }] : []
  })
}

// Definition edits.

const clampText = (s: string, max: number) => s.slice(0, max)

/** A prompt with the next free id, or undefined when the document holds the most it may. */
export function newPrompt(
  existing: readonly DocumentPrompt[],
  init: Partial<Omit<DocumentPrompt, 'id'>> = {},
): DocumentPrompt | undefined {
  if (existing.length >= MAX_PROMPTS) return undefined
  const given = init.label?.trim() ?? ''
  return {
    type: 'text',
    ...init,
    id: nextId(
      'p',
      existing.map((p) => p.id),
    ),
    label: clampText(
      given === '' ? `Prompt ${String(existing.length + 1)}` : given,
      MAX_PROMPT_LABEL,
    ),
  }
}

/** Adds a prompt made by `newPrompt` (as an update of the present document, so it never loses a concurrent edit). */
export function appendPrompt(d: DocumentDefinition, prompt: DocumentPrompt): DocumentDefinition {
  const list = promptsOf(d)
  if (list.length >= MAX_PROMPTS || list.some((p) => p.id === prompt.id)) return d
  return { ...d, prompts: [...list, prompt] }
}

export function addPrompt(
  d: DocumentDefinition,
  init: Partial<Omit<DocumentPrompt, 'id'>> = {},
): Result {
  const prompt = newPrompt(promptsOf(d), init)
  return prompt ? { definition: appendPrompt(d, prompt), id: prompt.id } : { definition: d }
}

/** Changes a prompt; a change of type or multi drops what no longer fits (default, list). */
export function updatePrompt(
  d: DocumentDefinition,
  id: string,
  patch: Partial<Omit<DocumentPrompt, 'id'>>,
): DocumentDefinition {
  const list = promptsOf(d)
  if (!list.some((p) => p.id === id)) return d
  return {
    ...d,
    prompts: normalizeDependencies(
      list.map((p) => {
        if (p.id !== id) return p
        const next: DocumentPrompt = { ...p, ...patch }
        if (patch.label !== undefined) next.label = clampText(patch.label, MAX_PROMPT_LABEL)
        if (next.type !== p.type) {
          delete next.default
          if (next.values?.kind === 'static') delete next.values
          if (next.type === 'boolean') next.multi = false
        }
        if (next.multi !== p.multi && next.default !== undefined) {
          const first = Array.isArray(next.default) ? next.default[0] : next.default
          if (first === undefined) delete next.default
          else next.default = next.multi ? [first] : first
        }
        return next
      }),
    ),
  }
}

/** Removes a prompt; filters that asked it lose their binding and are removed with it. */
export function removePrompt(d: DocumentDefinition, id: string): DocumentDefinition {
  const prompts = normalizeDependencies(promptsOf(d).filter((p) => p.id !== id))
  const queries = d.queries.map((q) => {
    if (!queryPromptIds(q.query).has(id)) return q
    if (q.query.kind === 'sql') {
      // The variable keeps its default and stops asking.
      const variables = sqlVariablesOf(q.query).map((v) =>
        v.prompt === id ? without(v, 'prompt') : v,
      )
      return { ...q, query: { ...q.query, variables } }
    }
    const filters = filtersOf(q.query).filter((f) => f.prompt !== id)
    const rest = without(q.query, 'filters')
    return { ...q, query: filters.length > 0 ? { ...rest, filters } : rest }
  })
  return { ...without(d, 'prompts'), queries, ...(prompts.length > 0 ? { prompts } : {}) }
}

/** Prompts a filter of this value type and arity can take. */
export const compatiblePrompts = (
  prompts: readonly DocumentPrompt[],
  type: PromptType,
  multi: boolean,
) => prompts.filter((p) => p.type === type && Boolean(p.multi) === multi)

/** Number of filters that use a prompt, across the queries of the document. */
export function promptUses(d: DocumentDefinition, id: string): number {
  return d.queries.reduce(
    (n, q) =>
      n +
      filtersOf(q.query).filter((f) => f.prompt === id).length +
      sqlVariablesOf(q.query).filter((v) => v.prompt === id).length,
    0,
  )
}

/** The text a value is shown as. */
export const valueText = (v: PromptValue) => String(v)

/** The query string with the `p.<id>` entries replaced by the given answers; other entries stay. */
export function searchWithAnswers(
  search: string,
  prompts: readonly DocumentPrompt[],
  answers: Answers,
): string {
  const params = new URLSearchParams(search)
  for (const key of [...params.keys()]) if (key.startsWith('p.')) params.delete(key)
  for (const [k, v] of answersToSearch(prompts, answers)) params.append(k, v)
  const out = params.toString()
  return out ? `?${out}` : ''
}
