// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Excel-style number format patterns for power users, for example
 * `#,##0.00`, `0.0%`, `#,##0;[Red](#,##0)`, `0.0,,"M"` or `0 "kr"`.
 *
 * Supported: up to three sections (positive; negative; zero), the digit
 * placeholders `0` and `#`, the thousands separator `,` (also as a trailing
 * scale of 1000 per comma), the decimal point `.`, `%`, quoted and escaped
 * literals, and the colours `[Red]`, `[Green]`, `[Blue]`. Separators follow
 * the locale, not the pattern.
 */

export interface PatternResult {
  text: string
  /** Colour named in the section, when any. */
  color?: string
}

interface Section {
  prefix: string
  suffix: string
  /** Minimum integer digits, from `0` placeholders. */
  minInt: number
  minFrac: number
  maxFrac: number
  grouping: boolean
  /** Divide by 1000 this many times. */
  scale: number
  percent: boolean
  color?: string
  /** True when the section has no digit placeholders and prints only text. */
  literal?: boolean
}

const COLORS: Record<string, string> = {
  red: '#c0392b',
  green: '#1e8449',
  blue: '#2471a3',
}

function parseSection(src: string): Section | null {
  const s: Section = {
    prefix: '',
    suffix: '',
    minInt: 0,
    minFrac: 0,
    maxFrac: 0,
    grouping: false,
    scale: 0,
    percent: false,
  }
  let seenNumber = false
  let inFrac = false
  let pendingCommas = 0
  let out = ''
  const flush = () => {
    if (seenNumber) s.suffix += out
    else s.prefix += out
    out = ''
  }
  for (let i = 0; i < src.length; i++) {
    const ch = src.charAt(i)
    if (ch === '"') {
      const end = src.indexOf('"', i + 1)
      if (end < 0) return null
      out += src.slice(i + 1, end)
      i = end
    } else if (ch === '\\') {
      out += src.charAt(++i)
    } else if (ch === '[') {
      const end = src.indexOf(']', i)
      if (end < 0) return null
      const name = src.slice(i + 1, end).toLowerCase()
      const color = COLORS[name]
      if (!color) return null
      s.color = color
      i = end
    } else if (ch === '0' || ch === '#') {
      if (seenNumber && out) return null // literal inside the number
      if (!seenNumber) flush()
      seenNumber = true
      pendingCommas = 0
      if (inFrac) {
        s.maxFrac++
        if (ch === '0') s.minFrac++
      } else if (ch === '0') s.minInt++
    } else if (ch === ',' && seenNumber) {
      pendingCommas++
    } else if (ch === ',' && !seenNumber) {
      s.grouping = true
    } else if (ch === '.' && !inFrac) {
      if (pendingCommas) s.grouping = true
      pendingCommas = 0
      inFrac = true
      seenNumber = true
    } else if (ch === '%') {
      s.percent = true
      out += '%'
    } else {
      out += ch
    }
  }
  if (!seenNumber) {
    if (!out) return null
    s.literal = true
    s.prefix = out
    return s
  }
  s.scale = pendingCommas
  // A comma between digit placeholders turns grouping on.
  if (/[0#],[0#]/.test(src.replace(/"[^"]*"/g, ''))) s.grouping = true
  flush()
  // `%` is part of the literal text, drop it from the suffix handling.
  return s
}

export interface CompiledPattern {
  format(value: number, locale: string): PatternResult
}

/** Returns null when the pattern is not valid, so callers can fall back. */
export function compilePattern(pattern: string): CompiledPattern | null {
  const parts = splitSections(pattern)
  if (parts.length === 0 || parts.length > 3) return null
  const sections = parts.map(parseSection)
  if (sections.some((s) => s === null)) return null
  const [pos, neg, zero] = sections as Section[]
  if (pos?.literal) return null
  return {
    format(value, locale) {
      const isZero = value === 0 && zero !== undefined
      const negative = value < 0 && neg !== undefined
      const sec = isZero ? zero : negative ? neg : pos
      if (!sec) return { text: String(value) }
      if (sec.literal) return { text: sec.prefix, ...(sec.color ? { color: sec.color } : {}) }
      // Without an explicit negative section Excel prefixes a minus.
      const sign = value < 0 && !negative ? '-' : ''
      let n = Math.abs(value)
      for (let i = 0; i < sec.scale; i++) n /= 1000
      if (sec.percent) n *= 100
      const digits = new Intl.NumberFormat(locale, {
        useGrouping: sec.grouping,
        minimumIntegerDigits: Math.max(1, sec.minInt),
        minimumFractionDigits: sec.minFrac,
        maximumFractionDigits: sec.maxFrac,
      }).format(n)
      return {
        text: `${sign}${sec.prefix}${digits}${sec.suffix}`,
        ...(sec.color ? { color: sec.color } : {}),
      }
    },
  }
}

function splitSections(pattern: string): string[] {
  const out: string[] = []
  let cur = ''
  let quoted = false
  for (let i = 0; i < pattern.length; i++) {
    const ch = pattern.charAt(i)
    if (ch === '"') quoted = !quoted
    if (ch === '\\') {
      cur += ch + pattern.charAt(++i)
      continue
    }
    if (ch === ';' && !quoted) {
      out.push(cur)
      cur = ''
    } else cur += ch
  }
  out.push(cur)
  return out
}

const cache = new Map<string, CompiledPattern | null>()

/** Formats with a pattern; undefined when the pattern is invalid. */
export function formatWithPattern(
  value: number,
  pattern: string,
  locale: string,
): PatternResult | undefined {
  let c = cache.get(pattern)
  if (c === undefined) {
    c = compilePattern(pattern)
    cache.set(pattern, c)
  }
  return c?.format(value, locale)
}
