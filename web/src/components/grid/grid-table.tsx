// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useVirtualizer } from '@tanstack/react-virtual'
import { ChevronDown, Copy, MousePointerClick, SquareDashedMousePointer } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { createFormatter, type FormatOptions } from '@/viz/format'
import { defaultLocale } from '@/viz/i18n'
import { isNumericType } from '@/viz/result'
import type { QueryResult } from '@/viz/types'
import { formatCell } from '@/grid/format'
import type { GridPivotInfo } from '@/grid/contract'
import { at } from '@/grid/util'

const ROW_HEIGHT = 32
/** Finger-sized rows on touch screens. */
const TOUCH_ROW_HEIGHT = 44

interface GridTableProps {
  result: QueryResult
  height?: number
  /** Server pivot description: adds a header band with the column keys. */
  pivot?: GridPivotInfo
  /** Display formats by column name; columns without one keep the default look. */
  formats?: Record<string, FormatOptions>
  /** Renders the column menu trigger content for a column. */
  columnMenu: (columnIndex: number, trigger: React.ReactNode) => React.ReactNode
}

/**
 * Keyboard-first virtualised grid. Arrow keys, Home/End, PageUp/PageDown move
 * between cells, Shift+arrows extends a rectangular selection, Ctrl/Cmd+C
 * copies it as tab-separated text (pastes straight into a spreadsheet).
 */
export function GridTable({ result, height = 460, pivot, formats, columnMenu }: GridTableProps) {
  const { t } = useTranslation()
  const scrollRef = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState({ r: 0, c: 0 })
  const [anchor, setAnchor] = useState({ r: 0, c: 0 })
  const [copied, setCopied] = useState<number | null>(null)
  // Touch has no Shift key: while this is on, a tap extends the selection.
  const [extend, setExtend] = useState(false)
  const rowHeight = useState(() =>
    globalThis.matchMedia('(pointer: coarse)').matches ? TOUCH_ROW_HEIGHT : ROW_HEIGHT,
  )[0]
  const rows = result.rowCount
  const locale = defaultLocale()
  const formatters = useMemo(
    () =>
      result.columns.map((col, c) => {
        const user = formats?.[col.name]
        return user ? createFormatter(col, locale, user, result.data[c]) : undefined
      }),
    [result, formats, locale],
  )
  const cols = result.columns.length

  // Pivot header band: the column key over the first column of each run, the value name below.
  const lead = pivot?.rowColumns.length ?? 0
  const cellAt = (c: number) => pivot?.cells[c - lead]
  const keyLabel = (c: number) => {
    const cell = cellAt(c)
    if (!cell) return ''
    return cell.total ? t('grid.pivotTotal') : cell.key.map((k) => String(k ?? '')).join(' / ')
  }
  const bands =
    pivot && pivot.cells.length > 0
      ? result.columns.map((_, c) =>
          c > lead && keyLabel(c) === keyLabel(c - 1) ? '' : keyLabel(c),
        )
      : null
  const shortName = (c: number) => (bands ? cellAt(c)?.value : undefined)

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Virtual returns functions that must not be memoised
  const virtualizer = useVirtualizer({
    count: rows,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => rowHeight,
    overscan: 10,
    initialRect: { width: 900, height },
  })
  const items = virtualizer.getVirtualItems()
  const padTop = items[0]?.start ?? 0
  const padBottom = virtualizer.getTotalSize() - (items[items.length - 1]?.end ?? 0)

  const focusCell = useRef(false)
  useEffect(() => {
    if (!focusCell.current) return
    focusCell.current = false
    scrollRef.current
      ?.querySelector<HTMLElement>(`[data-cell="${active.r}:${active.c}"]`)
      ?.focus({ preventScroll: true })
  }, [active, items.length])

  const move = useCallback(
    (r: number, c: number, extend: boolean) => {
      const next = { r: Math.max(0, Math.min(rows - 1, r)), c: Math.max(0, Math.min(cols - 1, c)) }
      setActive(next)
      if (!extend) setAnchor(next)
      focusCell.current = true
      virtualizer.scrollToIndex(next.r)
    },
    [rows, cols, virtualizer],
  )

  const sel = {
    r0: Math.min(active.r, anchor.r),
    r1: Math.max(active.r, anchor.r),
    c0: Math.min(active.c, anchor.c),
    c1: Math.max(active.c, anchor.c),
  }

  const copy = () => {
    const lines: string[] = []
    for (let r = sel.r0; r <= sel.r1; r++) {
      const cells: string[] = []
      for (let c = sel.c0; c <= sel.c1; c++)
        cells.push(formatCell(result.data[c]?.[r] ?? null, false).replace(/[\t\n]/g, ' '))
      lines.push(cells.join('\t'))
    }
    void (navigator.clipboard as Clipboard | undefined)?.writeText(lines.join('\n'))
    setCopied(lines.length)
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    const { r, c } = active
    const page = Math.max(1, Math.floor(height / rowHeight) - 1)
    const keys: Record<string, [number, number]> = {
      ArrowDown: [r + 1, c],
      ArrowUp: [r - 1, c],
      ArrowRight: [r, c + 1],
      ArrowLeft: [r, c - 1],
      PageDown: [r + page, c],
      PageUp: [r - page, c],
      Home: [e.ctrlKey || e.metaKey ? 0 : r, 0],
      End: [e.ctrlKey || e.metaKey ? rows - 1 : r, cols - 1],
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c') {
      e.preventDefault()
      copy()
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a') {
      e.preventDefault()
      setAnchor({ r: 0, c: 0 })
      setActive({ r: rows - 1, c: cols - 1 })
    } else if (keys[e.key]) {
      e.preventDefault()
      move(...at(keys, e.key), e.shiftKey)
    }
  }

  if (!rows) {
    return (
      <div className="rounded-md border px-4 py-10 text-center text-sm text-muted-foreground">
        {t('grid.empty')}
      </div>
    )
  }

  return (
    <div>
      <div ref={scrollRef} className="overflow-auto rounded-md border bg-card" style={{ height }}>
        <div
          role="grid"
          tabIndex={-1}
          aria-label={t('grid.gridLabel')}
          aria-rowcount={rows + 1}
          aria-colcount={cols}
          aria-multiselectable="true"
          className="table w-full border-collapse text-sm"
          onKeyDown={onKeyDown}
        >
          <div
            role="rowgroup"
            className="sticky top-0 z-10 table-header-group bg-muted shadow-[inset_0_-1px_0_var(--border)]"
          >
            {bands && (
              <div role="row" className="table-row">
                {bands.map((label, c) => (
                  <div
                    key={at(result.columns, c).name}
                    role="columnheader"
                    className="table-cell px-2 pt-1 text-left text-xs font-semibold whitespace-nowrap text-muted-foreground"
                  >
                    {label}
                  </div>
                ))}
              </div>
            )}
            <div role="row" className="table-row">
              {result.columns.map((col, c) => {
                const numeric = isNumericType(col.type)
                return (
                  <div
                    key={col.name}
                    role="columnheader"
                    className={cn(
                      'table-cell px-2 py-1 font-medium whitespace-nowrap',
                      numeric ? 'text-right' : 'text-left',
                    )}
                  >
                    {columnMenu(
                      c,
                      <Button
                        variant="ghost"
                        size="sm"
                        className="h-7 gap-1 px-2 font-medium pointer-coarse:h-11"
                        aria-label={t('grid.columnMenu', { name: col.name })}
                      >
                        {shortName(c) ?? col.name}
                        <ChevronDown aria-hidden="true" className="size-3.5 opacity-60" />
                      </Button>,
                    )}
                  </div>
                )
              })}
            </div>
          </div>
          <div role="rowgroup" className="table-row-group">
            {padTop > 0 && <div aria-hidden="true" style={{ height: padTop }} />}
            {items.map((item) => (
              <div
                key={item.index}
                role="row"
                className="table-row"
                aria-rowindex={item.index + 2}
                style={{ height: rowHeight }}
              >
                {result.columns.map((col, c) => {
                  const isActive = active.r === item.index && active.c === c
                  const selected =
                    item.index >= sel.r0 && item.index <= sel.r1 && c >= sel.c0 && c <= sel.c1
                  const numeric = isNumericType(col.type)
                  return (
                    <div
                      key={col.name}
                      role="gridcell"
                      data-cell={`${item.index}:${c}`}
                      aria-selected={selected}
                      tabIndex={isActive ? 0 : -1}
                      onMouseDown={(e) => {
                        move(item.index, c, e.shiftKey || extend)
                      }}
                      onPointerEnter={(e) => {
                        // Drag with a mouse or pen to select a range. A finger
                        // scrolls instead; use "Extend selection" there.
                        if (e.buttons === 1 && e.pointerType !== 'touch') move(item.index, c, true)
                      }}
                      className={cn(
                        'table-cell cursor-cell border-b px-3 whitespace-nowrap outline-none',
                        numeric && 'text-right tabular-nums',
                        selected && 'bg-primary/10',
                        isActive && 'ring-2 ring-ring ring-inset',
                      )}
                    >
                      {formatters[c]?.(result.data[c]?.[item.index] ?? null) ??
                        formatCell(result.data[c]?.[item.index] ?? null, numeric)}
                    </div>
                  )
                })}
              </div>
            ))}
            {padBottom > 0 && <div aria-hidden="true" style={{ height: padBottom }} />}
          </div>
        </div>
      </div>
      <div className="mt-1 flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-pressed={extend}
          onClick={() => {
            setExtend((v) => !v)
          }}
        >
          <MousePointerClick aria-hidden="true" />
          {t('grid.extendSelection')}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => {
            setAnchor({ r: 0, c: 0 })
            setActive({ r: rows - 1, c: cols - 1 })
          }}
        >
          <SquareDashedMousePointer aria-hidden="true" />
          {t('grid.selectAll')}
        </Button>
        <Button type="button" variant="outline" size="sm" onClick={copy}>
          <Copy aria-hidden="true" />
          {t('grid.copySelection')}
        </Button>
        <p className="min-h-4 text-xs text-muted-foreground" role="status">
          {copied !== null ? t('grid.copied', { count: copied }) : ''}
        </p>
      </div>
    </div>
  )
}
