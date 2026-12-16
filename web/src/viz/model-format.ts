import type { QueryResult } from './types'

/** The part of a semantic model definition that carries field formats. */
export interface FormatSource {
  name: string
<<<<<<< HEAD
  dimensions?: { name: string; label?: string; format?: string }[]
  measures?: { name: string; label?: string; format?: string }[]
  metrics?: { name: string; label?: string; format?: string }[]
}

/**
 * Copies the format and display label of each model field onto the result column of the same
 * name (so `sales.revenue` shows as "Revenue"), so charts and tables inherit it without further setup. A chart or
=======
  dimensions?: { name: string; format?: string }[]
  measures?: { name: string; format?: string }[]
  metrics?: { name: string; format?: string }[]
}

/**
 * Copies the format of each model field onto the result column of the same
 * name, so charts and tables inherit it without further setup. A chart or
>>>>>>> origin/main
 * column override still wins, because `createFormatter` merges user options
 * over the inferred ones. Columns that already carry a format are kept.
 */
export function withModelFormats(
  result: QueryResult,
  models: readonly FormatSource[],
): QueryResult {
  const formats = new Map<string, string>()
<<<<<<< HEAD
  const labels = new Map<string, string>()
  for (const m of models) {
    for (const f of [...(m.dimensions ?? []), ...(m.measures ?? []), ...(m.metrics ?? [])]) {
      if (f.label) {
        if (!labels.has(f.name)) labels.set(f.name, f.label)
        labels.set(`${m.name}.${f.name}`, f.label)
      }
=======
  for (const m of models) {
    for (const f of [...(m.dimensions ?? []), ...(m.measures ?? []), ...(m.metrics ?? [])]) {
>>>>>>> origin/main
      if (!f.format) continue
      if (!formats.has(f.name)) formats.set(f.name, f.format)
      formats.set(`${m.name}.${f.name}`, f.format)
    }
  }
<<<<<<< HEAD
  if (!formats.size && !labels.size) return result
=======
  if (!formats.size) return result
>>>>>>> origin/main
  return {
    ...result,
    columns: result.columns.map((c) => {
      const format = c.semantic?.format ?? formats.get(c.name)
<<<<<<< HEAD
      const label = c.label ?? labels.get(c.name)
      if (!format && !label) return c
      return {
        ...c,
        ...(label ? { label } : {}),
        ...(format ? { semantic: { ...c.semantic, format } } : {}),
      }
=======
      return format ? { ...c, semantic: { ...c.semantic, format } } : c
>>>>>>> origin/main
    }),
  }
}
