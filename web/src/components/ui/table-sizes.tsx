// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Free resizing of table columns and rows. Cells carry `data-col` with a key
 * for their column; a `ResizeGrip` in a cell changes the size. Once a column
 * is resized every column has a width of its own, so the others stay put.
 */
import { useRef, useState } from 'react'

import { cn } from '@/lib/utils'

export interface TableSizes {
  /** Column widths in pixels by column key. */
  widths: Record<string, number>
  /** The height of every data row: rows come and go with the data, so they share one. */
  rowHeight?: number | undefined
  headerHeight?: number | undefined
}

export const DEFAULT_COLUMN_WIDTH = 120
const WIDTH = { min: 24, max: 2000 }
const HEIGHT = { min: 20, max: 400 }
/** Two taps on a grip within this time fit the column to its content. */
const DOUBLE_TAP_MS = 350

export type GripTarget = { column: string } | { row: 'data' | 'header' }

const clamp = (v: number, { min, max }: { min: number; max: number }) =>
  Math.round(Math.min(max, Math.max(min, v)))

/** The rendered width of every column, read from the first cell of each. */
function measureColumns(table: HTMLTableElement): Record<string, number> {
  const out: Record<string, number> = {}
  for (const el of table.querySelectorAll<HTMLElement>('[data-col]')) {
    const key = el.dataset.col ?? ''
    if (!(key in out)) out[key] = clamp(el.offsetWidth || DEFAULT_COLUMN_WIDTH, WIDTH)
  }
  return out
}

/** The width a column needs for its content, by laying the table out freely for a moment. */
function measureContent(table: HTMLTableElement, key: string): number {
  const cols = [...table.querySelectorAll<HTMLElement>('col')]
  const before = {
    layout: table.style.tableLayout,
    width: table.style.width,
    cols: cols.map((c) => c.style.width),
  }
  table.style.tableLayout = 'auto'
  table.style.width = 'max-content'
  for (const c of cols) c.style.width = ''
  const natural = measureColumns(table)[key] ?? DEFAULT_COLUMN_WIDTH
  table.style.tableLayout = before.layout
  table.style.width = before.width
  cols.forEach((c, i) => {
    c.style.width = before.cols[i] ?? ''
  })
  return natural
}

export function useTableSizes(saved: TableSizes, onCommit?: (next: TableSizes) => void) {
  const [draft, setDraft] = useState<TableSizes>()
  const sizes = draft ?? saved
  return {
    sizes,
    resizable: onCommit !== undefined,
    preview: (next: TableSizes | undefined) => {
      setDraft(next)
    },
    commit: (next: TableSizes) => {
      setDraft(undefined)
      onCommit?.(next)
    },
  }
}

export type TableSizing = ReturnType<typeof useTableSizes>

/**
 * Props for the `<table>` and its `<colgroup>`. With no width set the table
 * lays itself out as usual.
 */
export function tableLayout(sizes: TableSizes, keys: readonly string[]) {
  const fixed = keys.some((k) => sizes.widths[k] !== undefined)
  const widths = keys.map((k) => sizes.widths[k] ?? DEFAULT_COLUMN_WIDTH)
  return {
    className: fixed
      ? '[&_td]:overflow-hidden [&_td]:text-ellipsis [&_th]:overflow-hidden [&_th]:text-ellipsis'
      : '',
    style: fixed
      ? ({
          tableLayout: 'fixed',
          width: widths.reduce((a, b) => a + b, 0),
        } satisfies React.CSSProperties)
      : undefined,
    colgroup: fixed ? (
      <colgroup>
        {keys.map((k, i) => (
          <col key={k} style={{ width: widths[i] }} />
        ))}
      </colgroup>
    ) : null,
  }
}

/**
 * The handle on the right edge of a column or the bottom edge of a row: drag
 * it (mouse, pen or finger), use the arrow keys, or tap twice to fit the
 * content. The cell it sits in must be positioned.
 */
export function ResizeGrip({
  sizing,
  target,
  label,
  focusable = true,
}: {
  sizing: TableSizing
  target: GripTarget
  label: string
  /** Only one grip per row height takes the keyboard focus; the others repeat it. */
  focusable?: boolean
}) {
  const column = 'column' in target
  const limits = column ? WIDTH : HEIGHT
  const drag = useRef<{
    from: number
    size: number
    scale: number
    base: TableSizes
    next?: TableSizes
  } | null>(null)
  const tapped = useRef(0)
  if (!sizing.resizable) return null

  /** The sizes as rendered now, so that changing one column keeps the others. */
  const measure = (grip: HTMLElement) => {
    // A grip is always a child of a cell of a table.
    const cell = grip.parentElement as HTMLElement // eslint-disable-line @typescript-eslint/non-nullable-type-assertion-style
    const table = grip.closest('table') as HTMLTableElement // eslint-disable-line @typescript-eslint/non-nullable-type-assertion-style
    const base: TableSizes = column
      ? { ...sizing.sizes, widths: { ...sizing.sizes.widths, ...measureColumns(table) } }
      : sizing.sizes
    const size = column ? cell.offsetWidth : cell.offsetHeight
    // The page may be zoomed to fit the screen: pointer distances are scaled back.
    const box = cell.getBoundingClientRect()
    const scale = (column ? box.width : box.height) / size || 1
    return { base, size, scale, table }
  }
  const withSize = (base: TableSizes, value: number | undefined): TableSizes => {
    const v = value === undefined ? undefined : clamp(value, limits)
    if ('column' in target) {
      return { ...base, widths: { ...base.widths, [target.column]: v ?? DEFAULT_COLUMN_WIDTH } }
    }
    return target.row === 'data' ? { ...base, rowHeight: v } : { ...base, headerHeight: v }
  }
  const fit = (grip: HTMLElement) => {
    const { base, table } = measure(grip)
    sizing.commit(
      withSize(base, 'column' in target ? measureContent(table, target.column) : undefined),
    )
  }
  const current =
    'column' in target
      ? sizing.sizes.widths[target.column]
      : sizing.sizes[target.row === 'data' ? 'rowHeight' : 'headerHeight']

  return (
    // A focusable separator is the ARIA pattern for a splitter; repeats are hidden.
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions
    <span
      role={focusable ? 'separator' : undefined}
      aria-hidden={focusable ? undefined : true}
      aria-label={focusable ? label : undefined}
      aria-orientation={focusable ? (column ? 'vertical' : 'horizontal') : undefined}
      aria-valuenow={focusable ? (current ?? limits.min) : undefined}
      aria-valuemin={focusable ? limits.min : undefined}
      aria-valuemax={focusable ? limits.max : undefined}
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
      tabIndex={focusable ? 0 : -1}
      data-testid={'column' in target ? `resize-col-${target.column}` : `resize-row-${target.row}`}
      className={cn(
        'absolute z-10 touch-none select-none hover:bg-primary/40 focus-visible:bg-primary focus-visible:outline-none active:bg-primary/60',
        column
          ? 'inset-y-0 right-0 w-2 cursor-col-resize border-r border-border pointer-coarse:w-5'
          : 'inset-x-0 bottom-0 h-1.5 cursor-row-resize pointer-coarse:h-3',
      )}
      onPointerDown={(e) => {
        // Not a header drag, and not a move of the block around the table.
        e.stopPropagation()
        e.preventDefault()
        if (e.button > 0) return
        // Absent in the test DOM.
        if ('setPointerCapture' in e.currentTarget) {
          e.currentTarget.setPointerCapture(e.pointerId)
        }
        const { base, size, scale } = measure(e.currentTarget)
        drag.current = { from: column ? e.clientX : e.clientY, size, scale, base }
      }}
      onPointerMove={(e) => {
        e.stopPropagation()
        const d = drag.current
        if (!d) return
        const delta = (column ? e.clientX : e.clientY) - d.from
        if (!d.next && Math.abs(delta) < 3) return
        d.next = withSize(d.base, d.size + delta / d.scale)
        sizing.preview(d.next)
      }}
      onPointerUp={(e) => {
        e.stopPropagation()
        const d = drag.current
        drag.current = null
        if (!d) return
        if (d.next) {
          tapped.current = 0
          sizing.commit(d.next)
        } else if (e.timeStamp - tapped.current < DOUBLE_TAP_MS) {
          tapped.current = 0
          fit(e.currentTarget)
        } else {
          tapped.current = e.timeStamp
        }
      }}
      onPointerCancel={() => {
        drag.current = null
        sizing.preview(undefined)
      }}
      onClick={(e) => {
        e.stopPropagation()
      }}
      onKeyDown={(e) => {
        const step = e.shiftKey ? 40 : 8
        const delta =
          e.key === (column ? 'ArrowRight' : 'ArrowDown')
            ? step
            : e.key === (column ? 'ArrowLeft' : 'ArrowUp')
              ? -step
              : 0
        if (!delta && e.key !== 'Enter') return
        e.preventDefault()
        e.stopPropagation()
        if (!delta) {
          fit(e.currentTarget)
          return
        }
        const { base, size } = measure(e.currentTarget)
        sizing.commit(withSize(base, size + delta))
      }}
    />
  )
}
