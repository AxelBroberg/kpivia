// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ArrowDownRight, ArrowRight, ArrowUpRight } from 'lucide-react'
import { lazy, Suspense, useMemo } from 'react'

import { createCellStyler, STATUS_ICON } from '../conditional'
import { computeKpi } from '../kpi-data'
import { columnLabel, getColumn } from '../result'
import type { VizContext } from '../visualization'

const EChart = lazy(() => import('../EChart'))

export function KpiCard({ ctx, height }: { ctx: VizContext; height: number }) {
  const { result, settings, palette: p, t, locale } = ctx
  const measure = settings.measures?.[0] ?? ''
  const kpi = useMemo(() => computeKpi(result, settings), [result, settings])
  const fmt = ctx.formatters[measure] ?? String
  const label = settings.title ?? columnLabel(getColumn(result, measure))
  const pct = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 1,
    signDisplay: 'never',
  })
  const status = useMemo(() => {
    const rules =
      settings.conditional?.filter((r) => r.column === measure && r.kind === 'threshold') ?? []
    if (!rules.length || kpi.value === null) return undefined
    const one = {
      columns: [getColumn(result, measure)],
      data: [[kpi.value]],
      rowCount: 1,
      truncated: false,
    }
    return createCellStyler(one, rules, p)(0, measure)?.status
  }, [settings.conditional, measure, kpi.value, result, p])

  const deltaColor =
    kpi.good === null
      ? p.textSecondary
      : kpi.good
        ? p.mode === 'light'
          ? '#006c10'
          : '#53c556'
        : p.decrease
  const Arrow =
    kpi.direction === 'up' ? ArrowUpRight : kpi.direction === 'down' ? ArrowDownRight : ArrowRight
  const deltaText =
    kpi.delta === null
      ? null
      : kpi.direction === 'flat'
        ? t('viz.noChange')
        : t(kpi.direction === 'up' ? 'viz.increase' : 'viz.decrease', {
            value: kpi.deltaRatio === null ? fmt(Math.abs(kpi.delta)) : pct.format(kpi.deltaRatio),
          })
  const comparisonLabel =
    (settings.comparison ?? (settings.target !== undefined ? 'target' : 'previous')) === 'target'
      ? t('viz.vsTarget')
      : t('viz.vsPrevious')

  const sparkHeight = Math.max(40, Math.min(80, height - 120))
  const spark = useMemo(
    () =>
      kpi.trend.length > 1
        ? {
            animation: false,
            aria: {
              enabled: true,
              label: {
                description: `${label}: ${kpi.trend.length} ${t('viz.desc.points', { count: kpi.trend.length })}`,
              },
            },
            grid: { left: 0, right: 0, top: 4, bottom: 4 },
            xAxis: { type: 'category' as const, show: false, boundaryGap: false },
            yAxis: { type: 'value' as const, show: false, scale: true },
            series: [
              {
                type: 'line' as const,
                data: kpi.trend,
                showSymbol: false,
                smooth: false,
                lineStyle: { width: 2, color: p.series[0] },
                areaStyle: { color: p.series[0], opacity: 0.1 },
              },
            ],
          }
        : null,
    [kpi.trend, p, label, t],
  )

  const valueText = fmt(kpi.value)
  // Scale the value down only as far as the card is narrow for it: 2.25rem
  // normally, smaller when its digits would not fit the card's width (a
  // container query unit, so it follows the card, not the screen).
  const valueLength = valueText.length + (status ? 2 : 0)
  const valueSize = `clamp(1.125rem, calc(100cqw / (${String(Math.max(valueLength, 1))} * 0.62)), 2.25rem)`

  return (
    <figure
      className="@container flex h-full min-w-0 flex-col justify-between gap-2"
      style={{ minHeight: height }}
    >
      <figcaption className="text-sm font-medium text-muted-foreground">{label}</figcaption>
      <div>
        <p
          data-kpi-value
          className="font-semibold tracking-tight tabular-nums"
          style={{ color: p.textPrimary, fontSize: valueSize }}
        >
          {status && (
            <span
              className="mr-2 align-middle text-2xl"
              style={{ color: p.status[status] }}
              title={status}
            >
              <span aria-hidden="true">{STATUS_ICON[status]}</span>
              <span className="sr-only">{status}: </span>
            </span>
          )}
          {valueText}
        </p>
        {deltaText && (
          <p
            className="mt-1 flex flex-wrap items-center gap-x-1 text-sm"
            style={{ color: deltaColor }}
          >
            <Arrow aria-hidden="true" className="size-4" />
            <span>{deltaText}</span>
            <span className="text-muted-foreground">
              {comparisonLabel} ({fmt(kpi.reference)})
            </span>
          </p>
        )}
      </div>
      {spark && (
        <Suspense fallback={<div style={{ height: sparkHeight }} />}>
          <EChart option={spark} height={sparkHeight} />
        </Suspense>
      )}
    </figure>
  )
}
