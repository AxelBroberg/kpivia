// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi, beforeAll } from 'vitest'

import '@/i18n'
import { ensureSections } from '@/i18n/sections'

import { TableStylePanel, type TableStyle } from './table-style-panel'

const columns = [{ name: 'revenue', type: 'float' as const, label: 'Revenue' }]

beforeAll(async () => {
  await ensureSections('format')
})

describe('TableStylePanel', () => {
  it('sets column alignment and hides a column', () => {
    const onChange = vi.fn<(s: TableStyle) => void>()
    render(<TableStylePanel columns={columns} style={{}} onChange={onChange} />)
    fireEvent.change(screen.getByLabelText('Alignment'), { target: { value: 'center' } })
    expect(onChange).toHaveBeenLastCalledWith({ columnStyle: { revenue: { align: 'center' } } })
    fireEvent.click(screen.getByLabelText('Hide column'))
    expect(onChange).toHaveBeenLastCalledWith({ columnStyle: { revenue: { hidden: true } } })
  })

  it('toggles totals and clears an emptied column style', () => {
    const onChange = vi.fn<(s: TableStyle) => void>()
    render(
      <TableStylePanel
        columns={columns}
        style={{ columnStyle: { revenue: { bold: true } } }}
        onChange={onChange}
      />,
    )
    fireEvent.click(screen.getByLabelText('Totals row'))
    expect(onChange).toHaveBeenLastCalledWith({
      columnStyle: { revenue: { bold: true } },
      totalsRow: true,
    })
    fireEvent.click(screen.getByLabelText('Bold'))
    expect(onChange).toHaveBeenLastCalledWith({ columnStyle: undefined })
  })
})
