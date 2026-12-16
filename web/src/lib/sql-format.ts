// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { SqlLanguage } from 'sql-formatter'

/** sql-formatter language for a connector kind; generic SQL when unknown. */
export function formatterLanguage(kind: string | undefined): SqlLanguage {
  switch (kind) {
    case 'postgres':
      return 'postgresql'
    case 'mysql':
      return 'mysql'
    case 'mssql':
      return 'transactsql'
    case 'sqlite':
      return 'sqlite'
    default:
      return 'sql'
  }
}

/**
 * Formats SQL for a connector kind. `{{name}}` variables are kept intact.
 * The formatter is loaded on first use. Throws on SQL it cannot parse.
 */
export async function formatSql(sql: string, kind: string | undefined): Promise<string> {
  const { format } = await import('sql-formatter')
  return format(sql, {
    language: formatterLanguage(kind),
    keywordCase: 'upper',
    paramTypes: { custom: [{ regex: String.raw`\{\{\s*[A-Za-z_]\w*\s*\}\}` }] },
  })
}
