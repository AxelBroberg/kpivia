// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Document variables (ADR-0029): named formulas that blocks use as calculated
 * columns. A variable is evaluated in the browser over a block's result rows
 * with the spreadsheet formula engine (`@/grid/formula`), which parses and runs
 * formulas without eval or Function (strict CSP). A formula reads result
 * columns by name (`[Revenue] / [Units]`), other variables by name, and may
 * aggregate (`SUM([Revenue])`), which gives the same value on every row.
 *
 * A block holds a variable as the assignment item `v:<variableId>`; the
 * calculated column of that item is named the same way in the shaped result.
 * Everything here is pure.
 */

import {
  compile,
  parse,
  referencedColumns,
  FormulaError,
  type Node,
  type Scope,
} from '@/grid/formula'
import type { Cell, ColumnType, QueryResult, ResultColumn } from '@/viz/types'

export interface Variable {
  id: string
  name: string
  formula: string
}

export const MAX_VARIABLES = 100
export const MAX_VARIABLE_NAME = 200
export const MAX_VARIABLE_FORMULA = 2000

const PREFIX = 'v:'
const ID_PATTERN = /^[a-zA-Z0-9_-]{1,64}$/

/** The assignment item (and result column name) of a variable. */
export const variableItem = (id: string) => `${PREFIX}${id}`
export const isVariableItem = (item: string) => item.startsWith(PREFIX)
export const variableIdOf = (item: string) => item.slice(PREFIX.length)

export const findVariable = (vars: readonly Variable[] | undefined, id: string) =>
  vars?.find((v) => v.id === id)

/** The variables a list of assignment items uses, in order and without repeats. */
export function itemVariables(items: readonly string[], vars: readonly Variable[] | undefined) {
  const out: Variable[] = []
  for (const it of items) {
    if (!isVariableItem(it)) continue
    const v = findVariable(vars, variableIdOf(it))
    if (v && !out.includes(v)) out.push(v)
  }
  return out
}

export type NameProblem = 'empty' | 'brackets' | 'padded' | 'taken' | 'long'

/** Why a variable name cannot be used, if it cannot (the Go validator checks the same). */
export function nameProblem(
  name: string,
  vars: readonly Variable[] | undefined,
  selfId?: string,
): NameProblem | undefined {
  if (name.trim() === '') return 'empty'
  if (name.length > MAX_VARIABLE_NAME) return 'long'
  if (/[[\]]/.test(name)) return 'brackets'
  if (name.trim() !== name) return 'padded'
  const lower = name.toLowerCase()
  if ((vars ?? []).some((v) => v.id !== selfId && v.name.toLowerCase() === lower)) return 'taken'
  return undefined
}

/** The first free `v<n>` id. */
export function newVariableId(vars: readonly Variable[]): string {
  const used = new Set(vars.map((v) => v.id))
  let n = vars.length + 1
  while (used.has(`v${String(n)}`)) n++
  return `v${String(n)}`
}

// Edits.

export function addVariable(
  vars: readonly Variable[] | undefined,
  name: string,
  formula: string,
): { variables: Variable[]; id?: string } {
  const list = vars ?? []
  const trimmed = name.trim()
  if (list.length >= MAX_VARIABLES || nameProblem(trimmed, list) || formula.length > 2000) {
    return { variables: [...list] }
  }
  const id = newVariableId(list)
  return { variables: [...list, { id, name: trimmed, formula }], id }
}

export function updateVariable(
  vars: readonly Variable[] | undefined,
  id: string,
  patch: { name?: string; formula?: string },
): Variable[] {
  const list = vars ?? []
  const cur = findVariable(list, id)
  if (!cur) return [...list]
  const name = patch.name?.trim() ?? cur.name
  const formula = patch.formula ?? cur.formula
  if (nameProblem(name, list, id) || formula.length > MAX_VARIABLE_FORMULA) return [...list]
  if (name === cur.name && formula === cur.formula) return [...list]
  return list.map((v) => (v.id === id ? { ...v, name, formula } : v))
}

/**
 * Renames a variable and rewrites the `[Old]` references of the other
 * variables' formulas, so a rename does not break formulas that use it.
 */
export function renameVariable(
  vars: readonly Variable[] | undefined,
  id: string,
  name: string,
): Variable[] {
  const list = vars ?? []
  const cur = findVariable(list, id)
  const next = name.trim()
  if (!cur || nameProblem(next, list, id) || cur.name === next) return [...list]
  const pattern = new RegExp(`\\[${escapeRegExp(cur.name)}\\]`, 'gi')
  return list.map((v) => {
    if (v.id === id) return { ...v, name: next }
    const formula = v.formula.replace(pattern, `[${next}]`)
    return formula.length <= MAX_VARIABLE_FORMULA ? { ...v, formula } : v
  })
}

const escapeRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

export function removeVariable(vars: readonly Variable[] | undefined, id: string): Variable[] {
  return (vars ?? []).filter((v) => v.id !== id)
}

export const validId = (id: string) => ID_PATTERN.test(id)

// Evaluation.

/** Functions that fold the whole result to one value. */
const AGGREGATES = new Set(['SUM', 'AVG', 'AVERAGE', 'MIN', 'MAX', 'COUNT'])

/** Whether a parsed formula is one aggregate of the result (`SUM([Revenue])`). */
export function isAggregate(node: Node): boolean {
  return node.k === 'call' && AGGREGATES.has(node.name.toUpperCase()) && node.by.length === 0
}

/** The text of an error from the formula engine, or from anything else that went wrong. */
const messageOf = (e: unknown) =>
  e instanceof FormulaError ? e.message : e instanceof Error ? e.message : String(e)

export type FormulaStatus =
  | { ok: true; aggregate: boolean; references: string[] }
  | { ok: false; message: string; position?: number }

const nameKey = (s: string) => s.toLowerCase()

/** Lookup of values by name, exact first and then case-insensitive (as the engine does). */
function scopeOf(rowCount: number, cols: ReadonlyMap<string, Cell[]>): Scope {
  return {
    rowCount,
    column: (n) => cols.get(n),
    columnNames: [...cols.keys()],
  }
}

/** The columns a formula can read: the result's columns by name and by label. */
function resultColumns(result: QueryResult): Map<string, Cell[]> {
  const cols = new Map<string, Cell[]>()
  result.columns.forEach((c, i) => {
    cols.set(c.name, result.data[i] ?? [])
  })
  result.columns.forEach((c, i) => {
    if (c.label && !cols.has(c.label)) cols.set(c.label, result.data[i] ?? [])
  })
  return cols
}

/**
 * Checks a formula without crashing: syntax first, then (when a result or its
 * column names are known) that every name it reads is a column or a variable
 * and that variables do not read each other in a circle.
 */
export function checkFormula(
  formula: string,
  vars: readonly Variable[],
  selfId: string | undefined,
  result?: QueryResult,
): FormulaStatus {
  if (formula.length > MAX_VARIABLE_FORMULA) {
    return {
      ok: false,
      message: `A formula has at most ${String(MAX_VARIABLE_FORMULA)} characters`,
    }
  }
  let ast: Node
  try {
    ast = parse(formula)
  } catch (e) {
    return {
      ok: false,
      message: messageOf(e),
      position: e instanceof FormulaError ? e.position : undefined,
    }
  }
  const references = [...referencedColumns(ast)]
  const aggregate = isAggregate(ast)
  if (!result) return { ok: true, aggregate, references }
  // Evaluate with this formula in place of the stored one, to find unknown names and cycles.
  const candidate = selfId
    ? vars.map((v) => (v.id === selfId ? { ...v, formula } : v))
    : [...vars, { id: '\u0000draft', name: '\u0000draft', formula }]
  const id = selfId ?? '\u0000draft'
  const out = evaluateAll(result, candidate, [id])
  const err = out.errors.get(id)
  if (err) return { ok: false, message: err.message, position: err.position }
  return { ok: true, aggregate, references }
}

interface Failure {
  message: string
  position?: number
}

interface Evaluated {
  values: Cell[]
  aggregate: boolean
}

/** Evaluates the variables `wanted` (and what they read) over a result. */
function evaluateAll(result: QueryResult, vars: readonly Variable[], wanted: readonly string[]) {
  const base = resultColumns(result)
  const done = new Map<string, Evaluated>()
  const errors = new Map<string, Failure>()
  const byName = new Map(vars.map((v) => [nameKey(v.name), v]))

  const run = (v: Variable, stack: readonly string[]): Evaluated | undefined => {
    const hit = done.get(v.id)
    if (hit) return hit
    if (errors.has(v.id)) return undefined
    const fail = (f: Failure): undefined => {
      errors.set(v.id, f)
      return undefined
    }
    if (stack.includes(v.id)) {
      fail({ message: `"${v.name}" refers to itself, directly or through other variables` })
      return
    }
    try {
      const ast = parse(v.formula)
      const cols = new Map(base)
      for (const ref of referencedColumns(ast)) {
        const known = [...base.keys()].some((k) => k === ref || nameKey(k) === nameKey(ref))
        if (known) continue
        const dep = byName.get(nameKey(ref))
        if (!dep) continue // the engine reports the unknown name, with a suggestion
        const value = run(dep, [...stack, v.id])
        if (!value) {
          const why = errors.get(dep.id)
          fail({ message: `"${dep.name}": ${why?.message ?? 'has an error'}` })
          return
        }
        cols.set(dep.name, value.values)
      }
      const compiled = compile(ast, scopeOf(result.rowCount, cols))
      const out = compiled.evaluate()
      if (out.errors > 0 && out.errors >= result.rowCount && out.firstError) {
        fail({ message: out.firstError })
        return
      }
      const value = { values: out.values, aggregate: isAggregate(ast) }
      done.set(v.id, value)
      return value
    } catch (e) {
      fail({
        message: messageOf(e),
        position: e instanceof FormulaError ? e.position : undefined,
      })
      return
    }
  }

  const byId = new Map(vars.map((v) => [v.id, v]))
  for (const id of wanted) {
    const v = byId.get(id)
    if (v) run(v, [])
  }
  return { done, errors }
}

const NUMERIC: ColumnType = 'float'

function columnFor(v: Variable, values: readonly Cell[]): ResultColumn {
  const present = values.filter((x): x is Exclude<Cell, null> => x !== null)
  let type: ColumnType = 'string'
  if (present.length === 0) type = NUMERIC
  else if (present.every((x) => typeof x === 'number')) type = NUMERIC
  else if (present.every((x) => typeof x === 'boolean')) type = 'boolean'
  const col: ResultColumn = { name: variableItem(v.id), label: v.name, type }
  if (type === NUMERIC) col.semantic = { role: 'measure' }
  return col
}

export interface WithVariables {
  result: QueryResult
  /** Variable id to the message of its error; its column is still added, empty. */
  errors: ReadonlyMap<string, Failure>
  /** Ids of variables that are one aggregate of the result (shown in a table footer). */
  aggregates: ReadonlySet<string>
}

/**
 * The result with one calculated column per used variable (`v:<id>`, labelled
 * with the variable's name), after the result's own columns. A variable with
 * an error gets an empty column, so a block keeps its shape.
 */
export function withVariables(
  result: QueryResult,
  vars: readonly Variable[],
  used: readonly string[],
): WithVariables {
  const list = used.filter((id) => vars.some((v) => v.id === id))
  if (list.length === 0) return { result, errors: new Map(), aggregates: new Set() }
  const { done, errors } = evaluateAll(result, vars, list)
  const columns = [...result.columns]
  const data = [...result.data]
  const aggregates = new Set<string>()
  for (const id of list) {
    const v = vars.find((x) => x.id === id)
    if (!v) continue
    const values = done.get(id)?.values ?? new Array<Cell>(result.rowCount).fill(null)
    if (done.get(id)?.aggregate) aggregates.add(id)
    columns.push(columnFor(v, values))
    data.push(values)
  }
  return { result: { ...result, columns, data }, errors, aggregates }
}
