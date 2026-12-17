// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { QueryResult } from '@/viz/types'

import { csvFileName, resultToCsv } from './csv'

const result = (types: ('string' | 'decimal' | 'integer')[], data: QueryResult['data']) =>
  ({
    columns: types.map((type, i) => ({ name: `c${i}`, type, label: `Col ${i}` })),
    data,
    rowCount: data[0]?.length ?? 0,
    truncated: false,
  }) as QueryResult

describe('resultToCsv', () => {
  it('writes labels, rows and CRLF line ends', () => {
    expect(
      resultToCsv(
        result(
          ['string', 'integer'],
          [
            ['a', 'b'],
            [1, 2],
          ],
        ),
      ),
    ).toBe('Col 0,Col 1\r\na,1\r\nb,2\r\n')
  })

  it('quotes commas, quotes and line breaks', () => {
    const csv = resultToCsv(result(['string'], [['a,b', 'say "hi"', 'x\ny']]))
    expect(csv).toBe('Col 0\r\n"a,b"\r\n"say ""hi"""\r\n"x\ny"\r\n')
  })

  it('writes null as an empty cell', () => {
    expect(resultToCsv(result(['string', 'integer'], [[null], [null]]))).toBe(
      'Col 0,Col 1\r\n,\r\n',
    )
  })

  it('neutralises text that would run as a formula', () => {
    const csv = resultToCsv(result(['string'], [['=1+1', '+1', '-1', '@SUM(A1)', '\tx', 'fine']]))
    expect(csv).toBe("Col 0\r\n'=1+1\r\n'+1\r\n'-1\r\n'@SUM(A1)\r\n'\tx\r\nfine\r\n")
  })

  it('neutralises a header that starts with a formula character', () => {
    const r = result(['string'], [['x']])
    r.columns = [{ name: 'c0', type: 'string', label: '=HYPERLINK("x")' }]
    expect(resultToCsv(r).split('\r\n')[0]).toBe('"\'=HYPERLINK(""x"")"')
  })

  it('keeps negative numbers, also as decimal strings, as numbers', () => {
    const csv = resultToCsv(
      result(
        ['decimal', 'integer'],
        [
          ['-12.50', '=cmd'],
          [-3, 4],
        ],
      ),
    )
    expect(csv).toBe("Col 0,Col 1\r\n-12.50,-3\r\n'=cmd,4\r\n")
  })
})

describe('csvFileName', () => {
  it('strips path characters and never returns an empty name', () => {
    expect(csvFileName('../a/b:c')).toBe('.._a_b_c.csv')
    expect(csvFileName('   ')).toBe('export.csv')
    expect(csvFileName('Försäljning 2026')).toBe('Försäljning 2026.csv')
  })
})
