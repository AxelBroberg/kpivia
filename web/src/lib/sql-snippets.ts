// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Reusable SQL snippets: a few built in, the rest saved in this browser. */

export interface Snippet {
  id: string
  name: string
  sql: string
  builtIn?: boolean
}

export const BUILT_IN_SNIPPETS: readonly Snippet[] = [
  {
    id: 'builtin-count',
    name: 'Row count',
    sql: 'SELECT COUNT(*) AS rows\nFROM table_name',
    builtIn: true,
  },
  {
    id: 'builtin-group',
    name: 'Group and count',
    sql: 'SELECT column_name, COUNT(*) AS rows\nFROM table_name\nGROUP BY column_name\nORDER BY rows DESC',
    builtIn: true,
  },
  {
    id: 'builtin-recent',
    name: 'Latest rows',
    sql: 'SELECT *\nFROM table_name\nORDER BY created_at DESC\nLIMIT 100',
    builtIn: true,
  },
]

export const SNIPPETS_KEY = 'kpivia-sql-snippets'

function isSnippet(value: unknown): value is Snippet {
  if (typeof value !== 'object' || value === null) return false
  const v = value as Record<string, unknown>
  return typeof v.id === 'string' && typeof v.name === 'string' && typeof v.sql === 'string'
}

export function loadSnippets(): Snippet[] {
  try {
    const raw = localStorage.getItem(SNIPPETS_KEY)
    const parsed: unknown = raw ? JSON.parse(raw) : []
    return Array.isArray(parsed)
      ? parsed.filter(isSnippet).map(({ id, name, sql }) => ({ id, name, sql }))
      : []
  } catch {
    return []
  }
}

export function saveSnippets(snippets: readonly Snippet[]): void {
  try {
    localStorage.setItem(SNIPPETS_KEY, JSON.stringify(snippets.filter((s) => !s.builtIn)))
  } catch {
    // Storage full or unavailable: snippets last for this visit only.
  }
}
