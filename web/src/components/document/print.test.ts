// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { DocumentDefinition } from './model'
import { DEFAULT_PRINT, printValid, readPrint, setReportPrint, writePrint } from './print'

const doc = (print?: Record<string, unknown>): DocumentDefinition => ({
  schemaVersion: 1,
  queries: [],
  reports: [{ id: 'r1', name: 'R', layout: 'print', blocks: [], print }],
})

describe('print settings', () => {
  it('defaults to A4 portrait with 15 mm margins and a page number footer', () => {
    expect(readPrint(undefined)).toEqual(DEFAULT_PRINT)
    expect(readPrint({ page: { size: 'B9', orientation: 'x' } })).toEqual(DEFAULT_PRINT)
  })

  it('reads and writes the page, header and footer, keeping unknown keys', () => {
    const settings = {
      ...DEFAULT_PRINT,
      size: 'Letter' as const,
      orientation: 'landscape' as const,
      header: 'Sales',
      footer: '',
    }
    const print = writePrint(settings, { schemaVersion: 1 })
    expect(print).toMatchObject({
      schemaVersion: 1,
      page: { size: 'Letter', orientation: 'landscape' },
      header: { text: 'Sales' },
      footer: { text: '' },
    })
    expect(readPrint(print)).toEqual(settings)
  })

  it('clamps margins read from a stored object', () => {
    expect(readPrint({ page: { margins: { top: 500, left: -3 } } }).margins).toMatchObject({
      top: 100,
      left: 0,
      right: 15,
    })
  })

  it('sets a report print object and is a no-op when nothing changes', () => {
    const d = doc()
    const next = setReportPrint(d, 'r1', { ...DEFAULT_PRINT, size: 'A3' })
    expect(next.reports[0]?.print).toMatchObject({ page: { size: 'A3' } })
    expect(setReportPrint(next, 'r1', { ...DEFAULT_PRINT, size: 'A3' })).toBe(next)
    expect(setReportPrint(d, 'nope', DEFAULT_PRINT)).toBe(d)
  })

  it('validates margins and text length', () => {
    expect(printValid(DEFAULT_PRINT)).toBe(true)
    expect(printValid({ ...DEFAULT_PRINT, margins: { ...DEFAULT_PRINT.margins, top: 101 } })).toBe(
      false,
    )
    expect(printValid({ ...DEFAULT_PRINT, header: 'x'.repeat(501) })).toBe(false)
  })
})
