// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Query variables for the SQL editor: `{{name}}` placeholders that the user
 * fills in next to the editor.
 *
 * The query API takes one SQL string, so values are substituted here as
 * literals. Every type is validated or escaped so a value can only ever be
 * one literal and never changes the statement's structure.
 */

export type ParamType = 'text' | 'number' | 'date' | 'boolean'

export interface ParamValue {
  type: ParamType
  value: string
}

export type ParamError = 'missing' | 'invalid'

export type ApplyResult = { ok: true; sql: string } | { ok: false; name: string; error: ParamError }

const PLACEHOLDER = /\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g

/** Variable names used in sql, in order of first use. */
export function findParams(sql: string): string[] {
  const names = new Set<string>()
  for (const match of sql.matchAll(PLACEHOLDER)) {
    const name = match[1]
    if (name) names.add(name)
  }
  return [...names]
}

const NUMBER = /^-?\d+(\.\d+)?$/
const DATE = /^\d{4}-\d{2}-\d{2}$/

/** The SQL literal for a value, or the reason it is not allowed. */
export function toLiteral(
  param: ParamValue,
): { ok: true; literal: string } | { ok: false; error: ParamError } {
  const value = param.value.trim()
  if (param.type === 'text') {
    if (param.value === '') return { ok: false, error: 'missing' }
    // Backslashes are escapes in some engines and NUL ends strings in others.
    if (param.value.includes('\\') || param.value.includes('\0')) {
      return { ok: false, error: 'invalid' }
    }
    return { ok: true, literal: `'${param.value.replaceAll("'", "''")}'` }
  }
  if (value === '') return { ok: false, error: 'missing' }
  if (param.type === 'number') {
    return NUMBER.test(value) ? { ok: true, literal: value } : { ok: false, error: 'invalid' }
  }
  if (param.type === 'boolean') {
    return value === 'true' || value === 'false'
      ? { ok: true, literal: value.toUpperCase() }
      : { ok: false, error: 'invalid' }
  }
  return DATE.test(value) ? { ok: true, literal: `'${value}'` } : { ok: false, error: 'invalid' }
}

/** Replaces every placeholder in sql with its literal. */
export function applyParams(sql: string, values: Record<string, ParamValue>): ApplyResult {
  let failure: { name: string; error: ParamError } | undefined
  const out = sql.replace(PLACEHOLDER, (_, name: string) => {
    if (failure) return ''
    const param = values[name] ?? { type: 'text', value: '' }
    const literal = toLiteral(param)
    if (!literal.ok) {
      failure = { name, error: literal.error }
      return ''
    }
    return literal.literal
  })
  return failure ? { ok: false, ...failure } : { ok: true, sql: out }
}
