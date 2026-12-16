// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import type { ColumnStyle, VizSettings } from '@/viz/settings'
import type { ResultColumn } from '@/viz/types'

/** The table settings this panel edits. */
export type TableStyle = Pick<VizSettings, 'columnStyle' | 'striped' | 'density' | 'totalsRow'>

function withoutKey<T extends object>(o: T, key: string): T {
  return Object.fromEntries(Object.entries(o).filter(([k]) => k !== key)) as T
}

const ALIGNS = ['left', 'center', 'right'] as const

/**
 * Table styling: per-column alignment, wrapping, width, bold and visibility,
 * plus striped rows, row density and a totals row. Every control is a labelled
 * field or checkbox with a 44 px touch target.
 */
export function TableStylePanel({
  columns,
  style,
  onChange,
}: {
  columns: readonly ResultColumn[]
  style: TableStyle
  onChange: (next: TableStyle) => void
}) {
  const { t } = useTranslation()
  const setColumn = (name: string, patch: Partial<ColumnStyle>) => {
    const merged = Object.fromEntries(
      Object.entries({ ...style.columnStyle?.[name], ...patch }).filter(
        ([, v]: [string, unknown]) => v !== undefined && v !== false,
      ),
    ) as ColumnStyle
    const rest = withoutKey(style.columnStyle ?? {}, name)
    const next = Object.keys(merged).length ? { ...rest, [name]: merged } : rest
    onChange({ ...style, columnStyle: Object.keys(next).length ? next : undefined })
  }
  const flag = (key: 'striped' | 'totalsRow', on: boolean) => {
    onChange({ ...style, [key]: on ? true : undefined })
  }
  return (
    <fieldset className="grid gap-3 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{t('format.table.title')}</legend>
      <div className="flex flex-wrap items-end gap-x-6 gap-y-2">
        <div className="grid gap-1">
          <Label htmlFor="table-density">{t('format.table.density')}</Label>
          <NativeSelect
            id="table-density"
            value={style.density ?? 'compact'}
            onChange={(e) => {
              onChange({
                ...style,
                density: e.target.value === 'comfortable' ? 'comfortable' : undefined,
              })
            }}
          >
            <option value="compact">{t('format.table.compact')}</option>
            <option value="comfortable">{t('format.table.comfortable')}</option>
          </NativeSelect>
        </div>
        <label className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-5"
            checked={style.striped ?? false}
            onChange={(e) => {
              flag('striped', e.target.checked)
            }}
          />
          {t('format.table.striped')}
        </label>
        <label className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-5"
            checked={style.totalsRow ?? false}
            onChange={(e) => {
              flag('totalsRow', e.target.checked)
            }}
          />
          {t('format.table.totals')}
        </label>
      </div>
      {columns.map((c) => {
        const cs = style.columnStyle?.[c.name] ?? {}
        const id = `col-${c.name}`
        return (
          <div key={c.name} className="grid gap-3 rounded-md border p-3 sm:grid-cols-4">
            <p className="text-sm font-medium sm:col-span-4">{c.label ?? c.name}</p>
            <div className="grid gap-1">
              <Label htmlFor={`${id}-align`}>{t('format.table.align')}</Label>
              <NativeSelect
                id={`${id}-align`}
                value={cs.align ?? ''}
                onChange={(e) => {
                  setColumn(c.name, { align: ALIGNS.find((a) => a === e.target.value) })
                }}
              >
                <option value="">{t('format.table.alignAuto')}</option>
                {ALIGNS.map((a) => (
                  <option key={a} value={a}>
                    {t(`format.table.${a}`)}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div className="grid gap-1">
              <Label htmlFor={`${id}-width`}>{t('format.table.width')}</Label>
              <Input
                id={`${id}-width`}
                inputMode="numeric"
                value={cs.width ?? ''}
                onChange={(e) => {
                  const n = Number(e.target.value)
                  setColumn(c.name, {
                    width:
                      e.target.value === '' || Number.isNaN(n) || n <= 0
                        ? undefined
                        : Math.round(n),
                  })
                }}
              />
            </div>
            {(['wrap', 'bold', 'hidden'] as const).map((key) => (
              <label key={key} className="flex min-h-11 items-center gap-2 self-end text-sm">
                <input
                  type="checkbox"
                  className="size-5"
                  checked={cs[key] ?? false}
                  onChange={(e) => {
                    setColumn(c.name, { [key]: e.target.checked })
                  }}
                />
                {t(`format.table.${key}`)}
              </label>
            ))}
          </div>
        )
      })}
    </fieldset>
  )
}
