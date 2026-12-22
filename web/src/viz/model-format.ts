// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { QueryResult } from './types'

/** The part of a semantic model definition that carries field formats. */
export interface FormatSource {
  name: string
  dimensions?: { name: string; label?: string; format?: string }[]
  measures?: { name: string; label?: string; format?: string }[]
  metrics?: { name: string; label?: string; format?: string }[]
}

/**
 * Copies the format and display label of each model field onto the result column of the same
 * name (so `sales.revenue` shows as "Revenue"), so charts and tables inherit it without further setup. A chart or
 * column override still wins, because `createFormatter` merges user options
 * over the inferred ones. Columns that already carry a format are kept.
 */
export function withModelFormats(
  result: QueryResult,
  models: readonly FormatSource[],
): QueryResult {
  const formats = new Map<string, string>()
  const labels = new Map<string, string>()
  for (const m of models) {
    for (const f of [...(m.dimensions ?? []), ...(m.measures ?? []), ...(m.metrics ?? [])]) {
      if (f.label) {
        if (!labels.has(f.name)) labels.set(f.name, f.label)
        labels.set(`${m.name}.${f.name}`, f.label)
      }
      if (!f.format) continue
      if (!formats.has(f.name)) formats.set(f.name, f.format)
      formats.set(`${m.name}.${f.name}`, f.format)
    }
  }
  if (!formats.size && !labels.size) return result
  return {
    ...result,
    columns: result.columns.map((c) => {
      const format = c.semantic?.format ?? formats.get(c.name)
      const label = c.label ?? labels.get(c.name)
      if (!format && !label) return c
      return {
        ...c,
        ...(label ? { label } : {}),
        ...(format ? { semantic: { ...c.semantic, format } } : {}),
      }
    }),
  }
}

/**
 * Says which columns of a semantic query's result are dimensions and which are
 * measures. The result only carries database types, by which a year or a code
 * that is grouped by would pass for a measure.
 */
export function withQueryRoles(
  result: QueryResult,
  query: { dimensions?: { field: string; grain?: string }[]; measures?: string[] },
): QueryResult {
  const dimensions = new Set(
    (query.dimensions ?? []).map((d) => (d.grain ? `${d.field}__${d.grain}` : d.field)),
  )
  const measures = new Set(query.measures ?? [])
  return {
    ...result,
    columns: result.columns.map((c) => {
      const role = dimensions.has(c.name)
        ? ('dimension' as const)
        : measures.has(c.name)
          ? ('measure' as const)
          : undefined
      return role ? { ...c, semantic: { ...c.semantic, role } } : c
    }),
  }
}
