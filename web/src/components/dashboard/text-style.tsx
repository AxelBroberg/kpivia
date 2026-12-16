// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import type { TextStyle } from './text-style-css'

function ColourInput({
  label,
  value,
  onChange,
}: {
  label: string
  value: string | undefined
  onChange: (c: string | undefined) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <div className="grid gap-1">
      <Label htmlFor={id}>{label}</Label>
      <div className="flex items-center gap-2">
        <Input
          id={id}
          type="color"
          className="h-11 w-16 p-1"
          value={value ?? '#000000'}
          onChange={(e) => {
            onChange(e.target.value)
          }}
        />
        {value && (
          <Button
            type="button"
            variant="outline"
            className="min-h-11"
            onClick={() => {
              onChange(undefined)
            }}
          >
            {t('dashboards.textStyle.clear')}
          </Button>
        )}
      </div>
    </div>
  )
}

/** Alignment, size and colours of a text card. */
export function TextStyleFields({
  style,
  onChange,
}: {
  style: TextStyle
  onChange: (s: TextStyle) => void
}) {
  const { t } = useTranslation()
  const alignId = useId()
  const sizeId = useId()
  const set = <K extends keyof TextStyle>(key: K, value: TextStyle[K] | undefined) => {
    const rest = Object.fromEntries(Object.entries(style).filter(([k]) => k !== key))
    onChange(value === undefined || value === '' ? rest : { ...rest, [key]: value })
  }
  return (
    <fieldset className="grid gap-3 rounded-md border p-3">
      <legend className="px-1 text-sm font-medium">{t('dashboards.textStyle.title')}</legend>
      <div className="grid grid-cols-2 gap-3">
        <div className="grid gap-1">
          <Label htmlFor={alignId}>{t('dashboards.textStyle.align')}</Label>
          <NativeSelect
            id={alignId}
            className="h-11"
            value={style.align ?? ''}
            onChange={(e) => {
              set('align', (e.target.value || undefined) as TextStyle['align'])
            }}
          >
            <option value="">{t('dashboards.textStyle.default')}</option>
            {(['left', 'centre', 'right'] as const).map((a) => (
              <option key={a} value={a}>
                {t(`dashboards.textStyle.aligns.${a}`)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div className="grid gap-1">
          <Label htmlFor={sizeId}>{t('dashboards.textStyle.size')}</Label>
          <NativeSelect
            id={sizeId}
            className="h-11"
            value={style.size ?? ''}
            onChange={(e) => {
              set('size', (e.target.value || undefined) as TextStyle['size'])
            }}
          >
            <option value="">{t('dashboards.textStyle.default')}</option>
            {(['small', 'normal', 'large', 'xlarge'] as const).map((z) => (
              <option key={z} value={z}>
                {t(`dashboards.textStyle.sizes.${z}`)}
              </option>
            ))}
          </NativeSelect>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <ColourInput
          label={t('dashboards.textStyle.colour')}
          value={style.colour}
          onChange={(c) => {
            set('colour', c)
          }}
        />
        <ColourInput
          label={t('dashboards.textStyle.background')}
          value={style.background}
          onChange={(c) => {
            set('background', c)
          }}
        />
      </div>
    </fieldset>
  )
}
