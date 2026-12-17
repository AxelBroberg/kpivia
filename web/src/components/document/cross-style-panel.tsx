// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { CROSS_ZONES, type CrossStyle, type CrossZone, type CrossZoneStyle } from '@/viz/settings'

/**
 * Cross table rules: lines between cells, totals, and the formatting of each
 * zone (header, row labels, body, totals). Every control has a 44 px target.
 */
export function CrossStylePanel({
  value,
  onChange,
}: {
  value: CrossStyle | undefined
  onChange: (next: CrossStyle | undefined) => void
}) {
  const { t } = useTranslation()
  const [zone, setZone] = useState<CrossZone>('header')
  const style = value ?? {}
  const z: CrossZoneStyle = style.zones?.[zone] ?? {}
  const set = (patch: Partial<CrossStyle>) => {
    onChange({ ...style, ...patch })
  }
  const setZoneStyle = (patch: Partial<CrossZoneStyle>) => {
    set({ zones: { ...style.zones, [zone]: { ...z, ...patch } } })
  }
  return (
    <fieldset className="grid gap-3 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{t('format.cross.title')}</legend>
      <div className="grid gap-1">
        <Label htmlFor="cross-borders">{t('format.cross.borders')}</Label>
        <NativeSelect
          id="cross-borders"
          value={style.borders ?? 'none'}
          onChange={(e) => {
            set({ borders: e.target.value as NonNullable<CrossStyle['borders']> })
          }}
        >
          {(['none', 'horizontal', 'vertical', 'grid'] as const).map((b) => (
            <option key={b} value={b}>
              {t(`format.cross.borders_${b}`)}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="grid gap-1">
        <Label htmlFor="cross-totals">{t('format.cross.totals')}</Label>
        <NativeSelect
          id="cross-totals"
          value={style.totals ?? 'row'}
          onChange={(e) => {
            set({ totals: e.target.value as NonNullable<CrossStyle['totals']> })
          }}
        >
          {(['none', 'row', 'column', 'both'] as const).map((b) => (
            <option key={b} value={b}>
              {t(`format.cross.totals_${b}`)}
            </option>
          ))}
        </NativeSelect>
      </div>
      <label className="flex min-h-11 items-center gap-2 text-sm">
        <input
          type="checkbox"
          className="size-5"
          checked={style.separators !== false}
          onChange={(e) => {
            set({ separators: e.target.checked ? undefined : false })
          }}
        />
        {t('format.cross.separators')}
      </label>
      <div className="grid gap-1">
        <Label htmlFor="cross-zone">{t('format.cross.zone')}</Label>
        <NativeSelect
          id="cross-zone"
          value={zone}
          onChange={(e) => {
            setZone(e.target.value as CrossZone)
          }}
        >
          {CROSS_ZONES.map((c) => (
            <option key={c} value={c}>
              {t(`format.cross.zone_${c}`)}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <label className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-5"
            checked={z.bold ?? false}
            onChange={(e) => {
              setZoneStyle({ bold: e.target.checked || undefined })
            }}
          />
          {t('format.cross.bold')}
        </label>
        <label className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-5"
            checked={z.italic ?? false}
            onChange={(e) => {
              setZoneStyle({ italic: e.target.checked || undefined })
            }}
          />
          {t('format.cross.italic')}
        </label>
      </div>
      <div className="grid gap-1">
        <Label htmlFor="cross-align">{t('format.cross.align')}</Label>
        <NativeSelect
          id="cross-align"
          value={z.align ?? ''}
          onChange={(e) => {
            const v = e.target.value
            setZoneStyle({ align: v === 'left' || v === 'center' || v === 'right' ? v : undefined })
          }}
        >
          <option value="">{t('format.cross.alignDefault')}</option>
          {(['left', 'center', 'right'] as const).map((a) => (
            <option key={a} value={a}>
              {t(`format.cross.align_${a}`)}
            </option>
          ))}
        </NativeSelect>
      </div>
      {(['fill', 'color'] as const).map((k) => (
        <div key={k} className="flex items-center gap-2">
          <Label htmlFor={`cross-${k}`} className="min-w-24">
            {t(`format.cross.${k}`)}
          </Label>
          <input
            id={`cross-${k}`}
            type="color"
            className="h-11 w-14 cursor-pointer rounded-md border bg-transparent p-1"
            value={z[k] ?? (k === 'fill' ? '#ffffff' : '#000000')}
            onChange={(e) => {
              setZoneStyle({ [k]: e.target.value })
            }}
          />
          {z[k] && (
            <button
              type="button"
              className="min-h-11 rounded-md px-3 text-sm underline"
              onClick={() => {
                setZoneStyle({ [k]: undefined })
              }}
            >
              {t('format.cross.clear')}
            </button>
          )}
        </div>
      ))}
      {value && (
        <button
          type="button"
          className="min-h-11 justify-self-start rounded-md px-3 text-sm underline"
          onClick={() => {
            onChange(undefined)
          }}
        >
          {t('format.cross.reset')}
        </button>
      )}
    </fieldset>
  )
}
