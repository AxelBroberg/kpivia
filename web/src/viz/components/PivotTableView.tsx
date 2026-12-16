// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMemo } from 'react'

import { createCellStyler } from '../conditional'
import { pivot } from '../pivot-data'
import { columnLabel, getColumn } from '../result'
import type { Cell } from '../types'
import type { VizContext } from '../visualization'

export function PivotTableView({ ctx, height }: { ctx: VizContext; height: number }) {
  const { result, settings, t, formatters } = ctx
  const rows = settings.pivotRows ?? (settings.dimension ? [settings.dimension] : [])
  const cols = settings.pivotColumns ?? (settings.breakout ? [settings.breakout] : [])
  const measure = settings.measures?.[0] ?? ''
  const agg = settings.aggregation ?? 'sum'
  const showTotals = settings.showTotals ?? true
  const rowsKey = rows.join('\u0000')
  const colsKey = cols.join('\u0000')
  const table = useMemo(
    () =>
      pivot(
        result,
        rowsKey ? rowsKey.split('\u0000') : [],
        colsKey ? colsKey.split('\u0000') : [],
        measure,
        agg,
      ),
    [result, rowsKey, colsKey, measure, agg],
  )
  const fmt = formatters[measure] ?? String
  const shade = useMemo(() => {
    const rule = settings.conditional?.find((r) => r.kind === 'scale' && r.column === measure)
    if (!rule) return null
    // Shade by pivot cell value: build a one-column result of all cells.
    const values: Cell[] = []
    table.rowKeys.forEach((_, r) => {
      table.colKeys.forEach((__, c) => values.push(table.cell(r, c)))
    })
    const styler = createCellStyler(
      {
        columns: [getColumn(result, measure)],
        data: [values],
        rowCount: values.length,
        truncated: false,
      },
      [rule],
      ctx.palette,
    )
    return (r: number, c: number) => styler(r * table.colKeys.length + c, measure)
  }, [settings.conditional, measure, table, result, ctx.palette])

  const keyLabel = (names: string[], key: Cell[]) =>
    key
      .map((k, i) => {
        if (k === null) return t('viz.null')
        const f = formatters[names[i] ?? '']
        return f ? f(k) : String(k)
      })
      .join(' · ')

  return (
    <div className="overflow-auto rounded-md border" style={{ maxHeight: height }}>
      <table className="w-full border-collapse text-sm">
        <caption className="sr-only">
          {t('viz.type.pivot')}: {columnLabel(getColumn(result, measure))}
        </caption>
        <thead className="sticky top-0 bg-background">
          <tr className="border-b">
            <th scope="col" className="px-3 py-2 text-left font-medium text-muted-foreground">
              {rows.map((r) => columnLabel(getColumn(result, r))).join(' · ')}
            </th>
            {table.colKeys.map((k, c) => (
              <th
                key={c}
                scope="col"
                className="px-3 py-2 text-right font-medium whitespace-nowrap text-muted-foreground"
              >
                {cols.length ? keyLabel(cols, k) : columnLabel(getColumn(result, measure))}
              </th>
            ))}
            {showTotals && cols.length > 0 && (
              <th scope="col" className="px-3 py-2 text-right font-semibold">
                {t('viz.total')}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {table.rowKeys.map((k, r) => (
            <tr key={r} className="border-b border-border/60">
              <th scope="row" className="px-3 py-1.5 text-left font-normal whitespace-nowrap">
                {keyLabel(rows, k)}
              </th>
              {table.colKeys.map((_, c) => {
                const s = shade?.(r, c)
                return (
                  <td
                    key={c}
                    className="px-3 py-1.5 text-right tabular-nums"
                    style={s ? { backgroundColor: s.background, color: s.color } : undefined}
                  >
                    {fmt(table.cell(r, c))}
                  </td>
                )
              })}
              {showTotals && cols.length > 0 && (
                <td className="px-3 py-1.5 text-right font-semibold tabular-nums">
                  {fmt(table.rowTotal(r))}
                </td>
              )}
            </tr>
          ))}
        </tbody>
        {showTotals && rows.length > 0 && (
          <tfoot>
            <tr className="border-t-2">
              <th scope="row" className="px-3 py-1.5 text-left font-semibold">
                {t('viz.total')}
              </th>
              {table.colKeys.map((_, c) => (
                <td key={c} className="px-3 py-1.5 text-right font-semibold tabular-nums">
                  {fmt(table.colTotal(c))}
                </td>
              ))}
              {cols.length > 0 && (
                <td className="px-3 py-1.5 text-right font-semibold tabular-nums">
                  {fmt(table.grandTotal)}
                </td>
              )}
            </tr>
          </tfoot>
        )}
      </table>
    </div>
  )
}
