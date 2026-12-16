// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import '@/i18n'
import { ensureSections } from '@/i18n/sections'
import type { QueryResult } from '@/viz/types'

import { ColumnFormatDialog } from './column-format-dialog'
import { GridTable } from './grid-table'

// jsdom has no layout, so the virtualiser would render no rows.
vi.mock('@tanstack/react-virtual', () => ({
  useVirtualizer: () => ({
    getVirtualItems: () => [{ index: 0, start: 0, end: 32 }],
    getTotalSize: () => 32,
    scrollToIndex: () => undefined,
  }),
}))

const result: QueryResult = {
  columns: [
    { name: 'region', type: 'string' },
    { name: 'revenue', type: 'float' },
  ],
  data: [['North'], [1234.5678]],
  rowCount: 1,
  truncated: false,
}

beforeAll(async () => {
  await ensureSections('grid', 'format')
})

describe('GridTable formats', () => {
  it('uses the default look without a format and the chosen format with one', () => {
    const { rerender } = render(<GridTable result={result} columnMenu={(_, trigger) => trigger} />)
    expect(screen.getByText(/^1,234\.5678$|^1.234,5678$/)).toBeInTheDocument()
    rerender(
      <GridTable
        result={result}
        formats={{ revenue: { pattern: '#,##0.00' } }}
        columnMenu={(_, trigger) => trigger}
      />,
    )
    expect(screen.getByText('1,234.57')).toBeInTheDocument()
  })
})

describe('ColumnFormatDialog', () => {
  it('edits the format of a numeric column', () => {
    const onChange = vi.fn()
    render(
      <ColumnFormatDialog
        result={result}
        column="revenue"
        value={undefined}
        onChange={onChange}
        onClose={() => undefined}
      />,
    )
    expect(screen.getByText('Format revenue')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Preset'), {
      target: { value: 'decimals2' },
    })
    expect(onChange).toHaveBeenCalledWith({ style: 'number', decimals: 2 })
  })
})
