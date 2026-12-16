// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { SQLNamespace } from '@codemirror/lang-sql'

import type { CatalogTable } from '@/api/sql'

/**
 * Completion namespace from the catalogue: `schema.table.column`, with the
 * schema level left out for engines without schemas. Tables are also offered
 * unqualified through `defaultSchema` handling in lang-sql.
 */
export function buildSchema(tables: readonly CatalogTable[]): SQLNamespace {
  const root: Record<string, Record<string, SQLNamespace>> = {}
  const flat: Record<string, SQLNamespace> = {}
  for (const table of tables) {
    const columns = table.columns.map((c) => ({
      label: c.name,
      type: 'property',
      detail: c.type,
      boost: 1,
    }))
    flat[table.name] = columns
    if (table.schema) {
      ;(root[table.schema] ??= {})[table.name] = columns
    }
  }
  return { ...flat, ...root }
}
