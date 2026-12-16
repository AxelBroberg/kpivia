// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { seriesColor, type ChartPalette } from '@/viz/palette'
import { isNumericType } from '@/viz/result'
import type { AxisStyle, VizSettings } from '@/viz/settings'
import type { ResultColumn } from '@/viz/types'

/** The chart settings this panel edits. */
export type ChartStyle = Pick<
  VizSettings,
  'seriesColors' | 'valueAxis' | 'categoryAxis' | 'legendPosition' | 'showLegend' | 'showValues'
>

function num(v: string): number | undefined {
  if (v.trim() === '') return undefined
  const n = Number(v)
  return Number.isNaN(n) ? undefined : n
}

function clean<T extends object>(o: T): T | undefined {
  const next = Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined && v !== ''))
  return Object.keys(next).length ? (next as T) : undefined
}

/**
 * Chart styling: series colours, axis titles and ranges, log scale,
 * gridlines, legend position and value labels. Colour pickers are native
 * inputs (full-size touch targets); nothing depends on hover.
 */
export function ChartStylePanel({
  columns,
  palette,
  style,
  onChange,
}: {
  columns: readonly ResultColumn[]
  palette: ChartPalette
  style: ChartStyle
  onChange: (next: ChartStyle) => void
}) {
  const { t } = useTranslation()
  const measures = columns.filter((c) => isNumericType(c.type))
  const set = (patch: Partial<ChartStyle>) => {
    onChange({ ...style, ...patch })
  }
  const setAxis = (key: 'valueAxis' | 'categoryAxis', patch: Partial<AxisStyle>) => {
    set({ [key]: clean({ ...style[key], ...patch }) })
  }
  const va = style.valueAxis ?? {}
  const ca = style.categoryAxis ?? {}
  return (
    <fieldset className="grid gap-3 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{t('format.chart.title')}</legend>
      <div className="grid gap-3 sm:grid-cols-2">
        {measures.map((c, i) => (
          <div key={c.name} className="grid gap-1">
            <Label htmlFor={`color-${c.name}`}>
              {t('format.chart.colorOf', { name: c.label ?? c.name })}
            </Label>
            <div className="flex items-center gap-2">
              <input
                id={`color-${c.name}`}
                type="color"
                className="h-11 w-14 cursor-pointer rounded-md border bg-transparent p-1"
                value={style.seriesColors?.[c.name] ?? seriesColor(palette, i)}
                onChange={(e) => {
                  set({ seriesColors: { ...style.seriesColors, [c.name]: e.target.value } })
                }}
              />
              {style.seriesColors?.[c.name] && (
                <button
                  type="button"
                  className="min-h-11 rounded-md px-3 text-sm underline"
                  onClick={() => {
                    set({
                      seriesColors: clean(
                        Object.fromEntries(
                          Object.entries(style.seriesColors ?? {}).filter(([k]) => k !== c.name),
                        ),
                      ),
                    })
                  }}
                >
                  {t('format.chart.resetColor')}
                </button>
              )}
            </div>
          </div>
        ))}
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="grid gap-1">
          <Label htmlFor="axis-v-title">{t('format.chart.valueTitle')}</Label>
          <Input
            id="axis-v-title"
            value={va.title ?? ''}
            onChange={(e) => {
              setAxis('valueAxis', { title: e.target.value })
            }}
          />
        </div>
        <div className="grid gap-1">
          <Label htmlFor="axis-c-title">{t('format.chart.categoryTitle')}</Label>
          <Input
            id="axis-c-title"
            value={ca.title ?? ''}
            onChange={(e) => {
              setAxis('categoryAxis', { title: e.target.value })
            }}
          />
        </div>
        <div className="grid gap-1">
          <Label htmlFor="axis-v-min">{t('format.chart.min')}</Label>
          <Input
            id="axis-v-min"
            inputMode="decimal"
            value={va.min ?? ''}
            onChange={(e) => {
              setAxis('valueAxis', { min: num(e.target.value) })
            }}
          />
        </div>
        <div className="grid gap-1">
          <Label htmlFor="axis-v-max">{t('format.chart.max')}</Label>
          <Input
            id="axis-v-max"
            inputMode="decimal"
            value={va.max ?? ''}
            onChange={(e) => {
              setAxis('valueAxis', { max: num(e.target.value) })
            }}
          />
        </div>
        <div className="grid gap-1">
          <Label htmlFor="legend-pos">{t('format.chart.legend')}</Label>
          <NativeSelect
            id="legend-pos"
            value={style.showLegend === false ? 'hidden' : (style.legendPosition ?? 'top')}
            onChange={(e) => {
              const v = e.target.value
              if (v === 'hidden') set({ showLegend: false })
              else if (v === 'top' || v === 'bottom' || v === 'right')
                set({ showLegend: true, legendPosition: v })
            }}
          >
            <option value="top">{t('format.chart.legendTop')}</option>
            <option value="bottom">{t('format.chart.legendBottom')}</option>
            <option value="right">{t('format.chart.legendRight')}</option>
            <option value="hidden">{t('format.chart.legendHidden')}</option>
          </NativeSelect>
        </div>
      </div>
      <div className="flex flex-wrap gap-x-6">
        {(
          [
            [
              'grid',
              va.grid !== false,
              (v: boolean) => {
                setAxis('valueAxis', { grid: v ? undefined : false })
              },
            ],
            [
              'log',
              va.log ?? false,
              (v: boolean) => {
                setAxis('valueAxis', { log: v ? true : undefined })
              },
            ],
            [
              'values',
              style.showValues ?? false,
              (v: boolean) => {
                set({ showValues: v })
              },
            ],
          ] as const
        ).map(([key, checked, on]) => (
          <label key={key} className="flex min-h-11 items-center gap-2 text-sm">
            <input
              type="checkbox"
              className="size-5"
              checked={checked}
              onChange={(e) => {
                on(e.target.checked)
              }}
            />
            {t(`format.chart.${key}`)}
          </label>
        ))}
      </div>
    </fieldset>
  )
}
