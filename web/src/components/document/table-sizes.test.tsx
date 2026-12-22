// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'

import {
  ResizeGrip,
  tableLayout,
  useTableSizes,
  type TableSizes,
} from '@/components/ui/table-sizes'

import { setTableSizes } from './model'

function Table({ onCommit }: { onCommit?: (s: TableSizes) => void }) {
  const [saved, setSaved] = useState<TableSizes>({ widths: {} })
  const sizing = useTableSizes(
    saved,
    onCommit &&
      ((next) => {
        onCommit(next)
        setSaved(next)
      }),
  )
  const sized = tableLayout(sizing.sizes, ['a', 'b'])
  return (
    <table style={sized.style}>
      {sized.colgroup}
      <tbody>
        <tr>
          <td data-col="a">
            a
            <ResizeGrip sizing={sizing} target={{ column: 'a' }} label="Width of a" />
            <ResizeGrip sizing={sizing} target={{ row: 'data' }} label="Row height" />
          </td>
          <td data-col="b">b</td>
        </tr>
      </tbody>
    </table>
  )
}

// The test DOM has no layout: every cell measures 0, so columns start at the default 120.
describe('table sizes', () => {
  it('resizes a column by dragging and keeps the others', () => {
    const commit = vi.fn()
    render(<Table onCommit={commit} />)
    const grip = screen.getByRole('separator', { name: 'Width of a' })
    fireEvent.pointerDown(grip, { pointerId: 1, button: 0, clientX: 100 })
    fireEvent.pointerMove(grip, { pointerId: 1, clientX: 60 })
    fireEvent.pointerUp(grip, { pointerId: 1, clientX: 60 })
    expect(commit).toHaveBeenCalledTimes(1)
    expect(commit.mock.calls[0]?.[0]).toMatchObject({ widths: { a: 24, b: 120 } })
    expect(screen.getByRole('table')).toHaveStyle({ tableLayout: 'fixed', width: '144px' })
  })

  it('resizes with the arrow keys', () => {
    const commit = vi.fn()
    render(<Table onCommit={commit} />)
    fireEvent.keyDown(screen.getByRole('separator', { name: 'Row height' }), { key: 'ArrowDown' })
    expect(commit.mock.calls[0]?.[0]).toMatchObject({ rowHeight: 20 })
  })

  it('has no grips when the table cannot be changed', () => {
    render(<Table />)
    expect(screen.queryByRole('separator')).not.toBeInTheDocument()
  })

  it('keeps sizes in the block format beside the column styles', () => {
    const d = {
      queries: [],
      reports: [
        {
          id: 'r',
          name: 'R',
          blocks: [
            {
              id: 'b',
              type: 'table',
              kind: 'vertical',
              x: 0,
              y: 0,
              w: 100,
              h: 100,
              format: { columnStyle: { a: { bold: true } } },
            },
          ],
        },
      ],
    } as unknown as Parameters<typeof setTableSizes>[0]
    const next = setTableSizes(d, 'r', 'b', { widths: { a: 80 }, rowHeight: 40 })
    expect(next.reports[0]?.blocks[0]?.format).toEqual({
      columnStyle: { a: { bold: true, width: 80 } },
      rowHeight: 40,
    })
  })
})
