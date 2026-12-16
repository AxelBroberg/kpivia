// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { DashboardDefinition } from './model'

export type DashboardParameter = NonNullable<DashboardDefinition['parameters']>[number]

/** What the viewer set, per parameter id. Never stored. */
export type ParameterValues = Record<string, number>

/** Initial values: every parameter's default. */
export function defaultParameterValues(params: readonly DashboardParameter[]): ParameterValues {
  return Object.fromEntries(params.map((p) => [p.id, p.default]))
}

/** The models a semantic query reads: the part before the dot of every field. */
function modelsOf(query: {
  measures?: string[]
  dimensions?: { field: string }[]
  filters?: { field: string }[]
  segments?: string[]
  sort?: { field: string }[]
}): Set<string> {
  const refs = [
    ...(query.measures ?? []),
    ...(query.dimensions ?? []).map((d) => d.field),
    ...(query.filters ?? []).map((f) => f.field),
    ...(query.segments ?? []),
    ...(query.sort ?? []).map((s) => s.field),
  ]
  return new Set(refs.map((r) => r.split('.')[0] ?? ''))
}

/**
 * The parameters to send with a semantic query: those whose model the query
 * reads, as `model.name` to number. Only parameters that differ from their
 * default are sent, so an untouched dashboard runs the same queries (and uses
 * the same cache entries) as before parameters existed.
 */
export function parametersFor(
  params: readonly DashboardParameter[],
  values: ParameterValues,
  query: Parameters<typeof modelsOf>[0],
): Record<string, number> | undefined {
  if (params.length === 0) return undefined
  const models = modelsOf(query)
  const out: Record<string, number> = {}
  for (const p of params) {
    const model = p.key.split('.')[0] ?? ''
    const v = values[p.id]
    if (models.has(model) && v !== undefined && v !== p.default) out[p.key] = v
  }
  return Object.keys(out).length > 0 ? out : undefined
}

/** Clamps a typed value into the parameter's range; undefined when not a number. */
export function clampParameter(p: DashboardParameter, raw: string | number): number | undefined {
  const n = typeof raw === 'number' ? raw : Number(raw.trim())
  if (raw === '' || !Number.isFinite(n)) return undefined
  const lo = p.min ?? -Infinity
  const hi = p.max ?? Infinity
  return Math.min(hi, Math.max(lo, n))
}
