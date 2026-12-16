// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { QueryResult } from './types'

/** The part of a semantic model definition that carries field formats. */
export interface FormatSource {
  name: string
  dimensions?: { name: string; format?: string }[]
  measures?: { name: string; format?: string }[]
  metrics?: { name: string; format?: string }[]
}

/**
 * Copies the format of each model field onto the result column of the same
 * name, so charts and tables inherit it without further setup. A chart or
 * column override still wins, because `createFormatter` merges user options
 * over the inferred ones. Columns that already carry a format are kept.
 */
export function withModelFormats(
  result: QueryResult,
  models: readonly FormatSource[],
): QueryResult {
  const formats = new Map<string, string>()
  for (const m of models) {
    for (const f of [...(m.dimensions ?? []), ...(m.measures ?? []), ...(m.metrics ?? [])]) {
      if (!f.format) continue
      if (!formats.has(f.name)) formats.set(f.name, f.format)
      formats.set(`${m.name}.${f.name}`, f.format)
    }
  }
  if (!formats.size) return result
  return {
    ...result,
    columns: result.columns.map((c) => {
      const format = c.semantic?.format ?? formats.get(c.name)
      return format ? { ...c, semantic: { ...c.semantic, format } } : c
    }),
  }
}
