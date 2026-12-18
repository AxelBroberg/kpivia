// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { SemanticQuery } from '@/lib/query-builder'

import type { DocumentDefinition } from './model'

const MAX_ITEMS = 12

/** The document's saved semantic queries (SQL queries cannot be checked against the catalogue). */
export function summaryItems(def: DocumentDefinition): { title: string; query: SemanticQuery }[] {
  return def.queries
    .filter((q) => Array.isArray(q.query.measures) || Array.isArray(q.query.dimensions))
    .slice(0, MAX_ITEMS)
    .map((q) => ({ title: q.name, query: q.query }))
}
