// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** The model a base query reads from: the part before the dot of its first field. */
export function baseModelName(base: {
  measures?: string[]
  dimensions?: { field: string }[]
}): string | undefined {
  const field = base.dimensions?.[0]?.field ?? base.measures?.[0]
  const dot = field?.indexOf('.') ?? -1
  return field && dot > 0 ? field.slice(0, dot) : undefined
}

/** A made-up name such as "Revenue band" as a model dimension name: revenue_band. */
export function dimensionNameFor(label: string): string {
  const slug = label
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
  return /^[a-z]/.test(slug) ? slug : slug ? `g_${slug}` : ''
}
