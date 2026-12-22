// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useVirtualizer } from '@tanstack/react-virtual'
import { useMemo, useRef, useState } from 'react'

import {
  ResizeGrip,
  tableLayout,
  useTableSizes,
  type TableSizes,
} from '@/components/ui/table-sizes'

import { cellCss, createCellStyler, STATUS_ICON } from '../conditional'
import { columnLabel, isNumericType, toNumber } from '../result'
import { sortedRowOrder, type SortState } from '../table-sort'
import type { VizContext } from '../visualization'

const ROW_HEIGHT = 32
const ROW_HEIGHT_COMFORTABLE = 44

const ALIGN = { left: 'text-left', center: 'text-center', right: 'text-right' } as const

export function DataTable({ ctx, height }: { ctx: VizContext; height: number }) {
  const { result, formatters, palette, t } = ctx
  const [sort, setSort] = useState<SortState>(null)
  const styles = useMemo(() => ctx.settings.columnStyle ?? {}, [ctx.settings.columnStyle])
  const visible = useMemo(
    () => result.columns.flatMap((c, i) => (styles[c.name]?.hidden ? [] : [{ col: c, index: i }])),
    [result.columns, styles],
  )
  const rowHeight = ctx.settings.density === 'comfortable' ? ROW_HEIGHT_COMFORTABLE : ROW_HEIGHT
  const alignOf = (name: string, numeric: boolean) =>
    ALIGN[styles[name]?.align ?? (numeric ? 'right' : 'left')]
  const totals = useMemo(() => {
    if (!ctx.settings.totalsRow) return null
    return visible.map(({ col, index }) => {
      if (!isNumericType(col.type)) return null
      let sum = 0
      for (const v of result.data[index] ?? []) sum += toNumber(v) ?? 0
      return sum
    })
  }, [ctx.settings.totalsRow, visible, result.data])
  const order = useMemo(() => sortedRowOrder(result, sort), [result, sort])
  const styler = useMemo(
    () => createCellStyler(result, ctx.settings.conditional ?? [], palette),
    [result, ctx.settings.conditional, palette],
  )
  const scrollRef = useRef<HTMLDivElement>(null)
  // Widths dragged here last as long as the table is open; saved ones come from the settings.
  const [resized, setResized] = useState<TableSizes>()
  const sizing = useTableSizes(
    resized ?? {
      widths: Object.fromEntries(
        Object.entries(styles).flatMap(([key, s]) => (s.width ? [[key, s.width]] : [])),
      ),
    },
    setResized,
  )
  const sized = tableLayout(
    sizing.sizes,
    visible.map(({ col }) => col.name),
  )
  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Virtual returns functions that must not be memoised
  const virtualizer = useVirtualizer({
    count: order.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => rowHeight,
    overscan: 12,
    initialRect: { width: 800, height },
  })
  const items = virtualizer.getVirtualItems()
  const padTop = items[0]?.start ?? 0
  const padBottom = virtualizer.getTotalSize() - (items[items.length - 1]?.end ?? 0)

  const toggle = (c: number) => {
    setSort((s) =>
      s?.column !== c
        ? { column: c, dir: 'asc' }
        : s.dir === 'asc'
          ? { column: c, dir: 'desc' }
          : null,
    )
  }

  return (
    <div
      ref={scrollRef}
      className="overflow-auto rounded-md border"
      style={{ height }}
      // Scrollable region must be reachable by keyboard.
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
      tabIndex={0}
      role="region"
      aria-label={ctx.settings.title ?? t('viz.type.table')}
    >
      <table
        className={`w-full border-collapse text-sm ${sized.className}`}
        style={sized.style}
        aria-rowcount={order.length + 1}
      >
        {sized.colgroup}
        <thead className="sticky top-0 z-10 bg-background shadow-[inset_0_-1px_0_var(--border)]">
          <tr>
            {visible.map(({ col: c, index: i }) => {
              const numeric = isNumericType(c.type)
              const active = sort?.column === i ? sort.dir : undefined
              return (
                <th
                  key={c.name}
                  scope="col"
                  aria-sort={
                    active === 'asc' ? 'ascending' : active === 'desc' ? 'descending' : 'none'
                  }
                  data-col={c.name}
                  aria-label={columnLabel(c)}
                  className={`relative px-3 py-2 pr-4 font-medium whitespace-nowrap text-muted-foreground ${alignOf(c.name, numeric)}`}
                >
                  <button
                    type="button"
                    onClick={() => {
                      toggle(i)
                    }}
                    className="inline-flex items-center gap-1 rounded-sm hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none pointer-coarse:min-h-11"
                  >
                    {columnLabel(c)}
                    <span aria-hidden="true" className="w-3 text-xs">
                      {active === 'asc' ? '▲' : active === 'desc' ? '▼' : ''}
                    </span>
                  </button>
                  <ResizeGrip
                    sizing={sizing}
                    target={{ column: c.name }}
                    label={t('viz.resizeColumn', { name: columnLabel(c) })}
                  />
                </th>
              )
            })}
          </tr>
        </thead>
        <tbody>
          {padTop > 0 && (
            <tr aria-hidden="true">
              <td style={{ height: padTop, padding: 0 }} colSpan={visible.length} />
            </tr>
          )}
          {items.map((item) => {
            const r = order[item.index] ?? 0
            return (
              <tr
                key={r}
                ref={virtualizer.measureElement}
                data-index={item.index}
                aria-rowindex={item.index + 2}
                className={`border-b border-border/60 hover:bg-muted/50 ${ctx.settings.striped && item.index % 2 === 1 ? 'bg-muted/30' : ''}`}
                style={{ height: rowHeight }}
              >
                {visible.map(({ col: c, index: ci }) => {
                  const cell = result.data[ci]?.[r] ?? null
                  const style = styler(r, c.name)
                  const fmt = formatters[c.name]
                  return (
                    <td
                      key={c.name}
                      data-col={c.name}
                      className={`px-3 py-1 ${styles[c.name]?.wrap ? 'break-words whitespace-normal' : 'whitespace-nowrap'} ${alignOf(c.name, isNumericType(c.type))} ${isNumericType(c.type) ? 'tabular-nums' : ''} ${styles[c.name]?.bold ? 'font-semibold' : ''}`}
                      style={cellCss(style)}
                    >
                      {style?.status && (
                        <span className="mr-1" title={style.status}>
                          <span aria-hidden="true">{STATUS_ICON[style.status]}</span>
                          <span className="sr-only">{style.status}: </span>
                        </span>
                      )}
                      {fmt ? fmt(cell) : String(cell)}
                    </td>
                  )
                })}
              </tr>
            )
          })}
          {padBottom > 0 && (
            <tr aria-hidden="true">
              <td style={{ height: padBottom, padding: 0 }} colSpan={visible.length} />
            </tr>
          )}
        </tbody>
        {totals && (
          <tfoot className="sticky bottom-0 bg-background font-semibold shadow-[inset_0_1px_0_var(--border)]">
            <tr>
              {visible.map(({ col: c }, i) => {
                const total = totals[i] ?? null
                const fmt = formatters[c.name]
                return (
                  <td
                    key={c.name}
                    className={`px-3 py-2 tabular-nums ${alignOf(c.name, isNumericType(c.type))}`}
                  >
                    {i === 0 && total === null
                      ? t('viz.total')
                      : total !== null && fmt
                        ? fmt(total)
                        : ''}
                  </td>
                )
              })}
            </tr>
          </tfoot>
        )}
      </table>
      {result.truncated && (
        <p className="sticky left-0 px-3 py-2 text-xs text-muted-foreground">
          {t('viz.truncated', { count: result.rowCount })}
        </p>
      )}
    </div>
  )
}
