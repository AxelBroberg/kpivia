// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * `{{name}}` variables of a SQL query stored in a document (ADR-0029). The
 * stored query declares them (type, default and the prompt that answers
 * them); the server binds the values as parameters. Here they are only
 * detected, declared and, for edited queries that run ad hoc, previewed.
 */

import { applyParams, findParams, type ParamValue } from '@/lib/sql-params'

import type { SqlVariable } from './model'
import type { Answers, DocumentPrompt, PromptValue } from './prompts'

export const MAX_SQL_VARIABLES = 50

export type VariableType = SqlVariable['type']

/** A value that is valid for the type, used when a variable is added or its type changes. */
export function zeroValue(type: VariableType, today = new Date()): string | number | boolean {
  switch (type) {
    case 'number':
      return 0
    case 'boolean':
      return false
    case 'date':
      return today.toISOString().slice(0, 10)
    default:
      return ''
  }
}

/**
 * The variables for a statement: those it uses, in order of first use, keeping
 * what was declared for a name and adding new names as text with an empty
 * default. Returns `existing` itself when nothing changes.
 */
export function reconcileVariables(
  sql: string,
  existing: SqlVariable[] | undefined,
): SqlVariable[] | undefined {
  const names = findParams(sql).slice(0, MAX_SQL_VARIABLES)
  const have = new Map((existing ?? []).map((v) => [v.name, v]))
  const next = names.map((name) => have.get(name) ?? { name, type: 'text' as const, default: '' })
  const same = next.length === (existing?.length ?? 0) && next.every((v, i) => v === existing?.[i])
  if (same) return existing
  return next.length > 0 ? next : undefined
}

/** The value of a variable for a preview: its default, else its prompt's default. */
function previewValue(v: SqlVariable, prompts: readonly DocumentPrompt[]): PromptValue | undefined {
  if (v.default !== undefined) return v.default
  const d = prompts.find((p) => p.id === v.prompt && !p.multi)?.default
  return Array.isArray(d) ? undefined : d
}

const text = (v: PromptValue | undefined) => (v === undefined ? '' : String(v))

/** The values the data preview runs with: the defaults. */
export function previewParams(
  variables: readonly SqlVariable[] | undefined,
  prompts: readonly DocumentPrompt[],
): Record<string, ParamValue> {
  return Object.fromEntries(
    (variables ?? []).map((v) => [v.name, { type: v.type, value: text(previewValue(v, prompts)) }]),
  )
}

/**
 * The statement of an edited query with its variables written out as literals,
 * for the ad hoc endpoint (saved queries are bound by the server instead). A
 * variable takes its prompt's answer, else its default. Undefined when a value
 * is missing or not valid for the type.
 */
export function adHocSql(
  sql: string,
  variables: readonly SqlVariable[] | undefined,
  prompts: readonly DocumentPrompt[],
  answers: Answers,
): string | undefined {
  if (findParams(sql).length === 0) return sql
  const values: Record<string, ParamValue> = {}
  for (const v of variables ?? []) {
    const answer = v.prompt ? answers[v.prompt]?.[0] : undefined
    values[v.name] = { type: v.type, value: text(answer ?? previewValue(v, prompts)) }
  }
  const applied = applyParams(sql, values)
  return applied.ok ? applied.sql : undefined
}
