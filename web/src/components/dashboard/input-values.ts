// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { InputColumn, InputValues } from '@/api/inputs'

/** What a person typed per column, as text. */
export type InputDraft = Record<string, string>

/** Draft text of existing values. */
export function draftFromValues(columns: readonly InputColumn[], values: InputValues): InputDraft {
  const out: InputDraft = {}
  for (const c of columns) {
    const v = values[c.name]
    if (v === undefined || v === null) out[c.name] = ''
    else if (c.type === 'timestamp' && typeof v === 'string') out[c.name] = v.slice(0, 16)
    else
      out[c.name] = typeof v === 'string' || typeof v === 'number' ? String(v) : JSON.stringify(v)
  }
  return out
}

export type InputErrors = Record<string, 'required' | 'type' | 'range' | 'length' | 'pattern'>

/**
 * Turns a draft into typed values and lists what is wrong. This mirrors the
 * server's rules for quick feedback; the server remains the authority.
 * `skip` leaves columns out (restricted columns the viewer cannot see).
 */
export function valuesFromDraft(
  columns: readonly InputColumn[],
  draft: InputDraft,
): { values: InputValues; errors: InputErrors } {
  const values: InputValues = {}
  const errors: InputErrors = {}
  for (const c of columns) {
    if (c.restricted) continue
    const raw = (draft[c.name] ?? '').trim()
    if (raw === '') {
      if (c.type === 'boolean' && !c.required) continue
      if (c.required) errors[c.name] = 'required'
      continue
    }
    switch (c.type) {
      case 'integer':
      case 'number': {
        const n = Number(raw)
        if (!Number.isFinite(n) || (c.type === 'integer' && !Number.isInteger(n))) {
          errors[c.name] = 'type'
        } else if ((c.min !== undefined && n < c.min) || (c.max !== undefined && n > c.max)) {
          errors[c.name] = 'range'
        } else values[c.name] = n
        break
      }
      case 'boolean':
        values[c.name] = raw === 'true'
        break
      case 'timestamp': {
        const d = new Date(raw)
        if (Number.isNaN(d.getTime())) errors[c.name] = 'type'
        else values[c.name] = d.toISOString()
        break
      }
      case 'text': {
        const len = Array.from(raw).length
        if (
          (c.minLength !== undefined && len < c.minLength) ||
          (c.maxLength !== undefined && len > c.maxLength)
        ) {
          errors[c.name] = 'length'
        } else if (c.pattern && !safePattern(c.pattern).test(raw)) {
          errors[c.name] = 'pattern'
        } else values[c.name] = raw
        break
      }
      default:
        // date and enum: the controls only offer valid values; the server checks.
        values[c.name] = raw
    }
  }
  return { values, errors }
}

function safePattern(p: string): RegExp {
  try {
    return new RegExp(`^(?:${p})$`, 'u')
  } catch {
    // The server's RE2 syntax may differ; do not block on what the browser cannot parse.
    return /^[\s\S]*$/
  }
}
