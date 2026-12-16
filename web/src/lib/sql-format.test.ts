// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { formatSql, formatterLanguage } from './sql-format'

describe('formatSql', () => {
  it('formats and upper-cases keywords', async () => {
    expect(await formatSql('select a,b from t where a=1', 'postgres')).toBe(
      'SELECT\n  a,\n  b\nFROM\n  t\nWHERE\n  a = 1',
    )
  })

  it('keeps variables intact', async () => {
    const out = await formatSql('select * from t where a = {{ min_a }} and b={{b}}', 'mysql')
    expect(out).toContain('{{ min_a }}')
    expect(out).toContain('{{b}}')
  })

  it('maps kinds to formatter languages', () => {
    expect(formatterLanguage('mssql')).toBe('transactsql')
    expect(formatterLanguage('clickhouse')).toBe('sql')
    expect(formatterLanguage(undefined)).toBe('sql')
  })
})
