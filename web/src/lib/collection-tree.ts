// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Collection } from '@/api/content'

/** Collections in tree order with their depth, for indented lists. */
export function flattenCollections(
  collections: Collection[],
): { collection: Collection; depth: number }[] {
  const known = new Set(collections.map((c) => c.id))
  const children = new Map<string | null, Collection[]>()
  for (const c of collections) {
    // A collection whose parent is not visible is shown at the top.
    const key = c.parentId && known.has(c.parentId) ? c.parentId : null
    children.set(key, [...(children.get(key) ?? []), c])
  }
  const out: { collection: Collection; depth: number }[] = []
  const walk = (parent: string | null, depth: number) => {
    for (const c of children.get(parent) ?? []) {
      out.push({ collection: c, depth })
      walk(c.id, depth + 1)
    }
  }
  walk(null, 0)
  return out
}
