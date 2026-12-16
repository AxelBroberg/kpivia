// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { GridFunction } from './contract'
import type { FnCategory, FnDoc } from './formula'

const CATEGORY: Record<GridFunction['category'], FnCategory> = {
  math: 'math',
  statistics: 'aggregate',
  text: 'text',
  date: 'date',
  logical: 'logic',
  lookup: 'logic',
  aggregate: 'aggregate',
  window: 'window',
  group: 'group',
}

/** Maps the server's function metadata to what autocomplete and inline help show. */
export function toFnDocs(functions: readonly GridFunction[]): FnDoc[] {
  return functions.map((f) => {
    const args = f.args ?? []
    return {
      name: f.name,
      category: CATEGORY[f.category],
      signature: f.signature,
      description: f.summary,
      example: f.examples?.[0]?.formula ?? f.signature,
      min: args.filter((a) => !a.optional && !a.variadic).length,
      max: args.some((a) => a.variadic) ? 99 : args.length,
    }
  })
}
