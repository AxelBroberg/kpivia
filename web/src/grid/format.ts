// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { toNumber } from '@/viz/result'
import type { Cell } from '@/viz/types'

import { at } from './util'

export const formatCell = (c: Cell, numeric: boolean, locale?: string): string => {
  if (c === null) return ''
  if (typeof c === 'boolean') return c ? 'TRUE' : 'FALSE'
  if (numeric) {
    const n = toNumber(c)
    if (n !== null) return n.toLocaleString(locale ?? defaultLocale(), { maximumFractionDigits: 4 })
  }
  return String(c)
}

/** Finds the function call the caret is inside and which argument it is in. */
export function callAt(text: string, caret: number): { name: string; arg: number } | null {
  let depth = 0
  let arg = 0
  let inStr = false
  let inRef = false
  for (let i = caret - 1; i >= 0; i--) {
    const ch = text.charAt(i)
    if (ch === '"') inStr = !inStr
    if (inStr) continue
    if (ch === ']') inRef = true
    else if (ch === '[') inRef = false
    if (inRef) continue
    if (ch === ')') depth++
    else if (ch === ',' && depth === 0) arg++
    else if (ch === '(') {
      if (depth === 0) {
        const m = /([\p{L}_][\p{L}\p{N}_.]*)\s*$/u.exec(text.slice(0, i))
        return m ? { name: at(m, 1).toUpperCase(), arg } : null
      }
      depth--
    }
  }
  return null
}
