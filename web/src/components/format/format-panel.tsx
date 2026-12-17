// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { createFormatter, type FormatOptions } from '@/viz/format'
import { CURRENCIES, NUMBER_PRESETS, presetIdOf } from '@/viz/format-presets'
import { compilePattern } from '@/viz/pattern'
import { isNumericType } from '@/viz/result'
import type { Cell, ResultColumn } from '@/viz/types'

/** Values shown in the live preview: real data first, then a negative and zero. */
function previewValues(sample: readonly Cell[]): number[] {
  const real = sample.filter((v): v is number => typeof v === 'number').slice(0, 3)
  const first = real[0] ?? 1234.5678
  return [...real, ...(real.length ? [] : [first]), -Math.abs(first), 0]
}

/**
 * Edits the format of one numeric column: presets, decimals, currency,
 * prefix and suffix, and an Excel-style custom pattern, with a live preview.
 * Targets are 44 px on touch screens; nothing depends on hover.
 */
export function FormatPanel({
  column,
  sample,
  value,
  locale,
  onChange,
}: {
  column: ResultColumn
  sample: readonly Cell[]
  value: FormatOptions | undefined
  locale: string
  onChange: (next: FormatOptions | undefined) => void
}) {
  const { t } = useTranslation()
  const id = `fmt-${column.name}`
  if (!isNumericType(column.type)) return null
  const current = value ?? {}
  const preset = presetIdOf(value)
  const patternInvalid = !!current.pattern && compilePattern(current.pattern) === null
  // A valid custom pattern decides the grouping; compact and duration do not group.
  const patternWins = !!current.pattern && !patternInvalid
  const groupsDigits = current.style !== 'compact' && current.style !== 'duration'
  const fmt = createFormatter(
    column,
    locale,
    patternInvalid ? { ...current, pattern: undefined } : current,
  )
  const set = (patch: Partial<FormatOptions>) => {
    const merged: FormatOptions = { ...current, ...patch }
    const next = Object.fromEntries(
      Object.entries(merged).filter(([, v]) => v !== undefined && v !== ''),
    ) as FormatOptions
    onChange(Object.keys(next).length ? next : undefined)
  }
  return (
    <fieldset className="grid gap-3 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{column.label ?? column.name}</legend>
      <div className="grid gap-1">
        <Label htmlFor={`${id}-preset`}>{t('format.preset')}</Label>
        <NativeSelect
          id={`${id}-preset`}
          value={preset}
          onChange={(e) => {
            const p = NUMBER_PRESETS.find((x) => x.id === e.target.value)
            if (!p) return
            // The thousands switch is kept across presets.
            const next: FormatOptions = {
              ...p.options,
              ...(current.thousands === undefined ? {} : { thousands: current.thousands }),
            }
            onChange(Object.keys(next).length ? next : undefined)
          }}
        >
          {NUMBER_PRESETS.map((p) => (
            <option key={p.id} value={p.id}>
              {t(`format.presets.${p.id}` as 'format.presets.auto')}
            </option>
          ))}
          {preset === 'custom' && <option value="custom">{t('format.presets.custom')}</option>}
        </NativeSelect>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="grid gap-1">
          <Label htmlFor={`${id}-decimals`}>{t('format.decimals')}</Label>
          <Input
            id={`${id}-decimals`}
            type="number"
            inputMode="numeric"
            min={0}
            max={10}
            value={current.decimals ?? ''}
            onChange={(e) => {
              const n = e.target.value === '' ? undefined : Number(e.target.value)
              set({
                decimals: n === undefined ? undefined : Math.min(10, Math.max(0, Math.trunc(n))),
              })
            }}
          />
        </div>
        {current.style === 'currency' && (
          <div className="grid gap-1">
            <Label htmlFor={`${id}-currency`}>{t('format.currency')}</Label>
            <NativeSelect
              id={`${id}-currency`}
              value={current.currency ?? 'USD'}
              onChange={(e) => {
                set({ currency: e.target.value })
              }}
            >
              {CURRENCIES.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </NativeSelect>
          </div>
        )}
        <div className="grid gap-1">
          <Label htmlFor={`${id}-prefix`}>{t('format.prefix')}</Label>
          <Input
            id={`${id}-prefix`}
            value={current.prefix ?? ''}
            onChange={(e) => {
              set({ prefix: e.target.value })
            }}
          />
        </div>
        <div className="grid gap-1">
          <Label htmlFor={`${id}-suffix`}>{t('format.suffix')}</Label>
          <Input
            id={`${id}-suffix`}
            value={current.suffix ?? ''}
            onChange={(e) => {
              set({ suffix: e.target.value })
            }}
          />
        </div>
      </div>
      {groupsDigits && (
        <div className="grid gap-1">
          <label
            htmlFor={`${id}-thousands`}
            className="flex min-h-11 items-center gap-3 text-sm font-medium"
          >
            <input
              id={`${id}-thousands`}
              type="checkbox"
              role="switch"
              className="size-6"
              checked={patternWins ? false : (current.thousands ?? true)}
              disabled={patternWins}
              aria-describedby={patternWins ? `${id}-thousands-hint` : undefined}
              onChange={(e) => {
                set({ thousands: e.target.checked })
              }}
            />
            {t('format.thousands')}
          </label>
          {patternWins && (
            <p id={`${id}-thousands-hint`} className="text-xs text-muted-foreground">
              {t('format.thousandsPatternHint')}
            </p>
          )}
        </div>
      )}
      <div className="grid gap-1">
        <Label htmlFor={`${id}-pattern`}>{t('format.pattern')}</Label>
        <Input
          id={`${id}-pattern`}
          className="font-mono"
          placeholder={'#,##0.00;[Red]-#,##0.00'}
          value={current.pattern ?? ''}
          aria-invalid={patternInvalid}
          aria-describedby={`${id}-pattern-hint`}
          onChange={(e) => {
            set({ pattern: e.target.value })
          }}
        />
        <p
          id={`${id}-pattern-hint`}
          className={patternInvalid ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}
        >
          {patternInvalid ? t('format.patternInvalid') : t('format.patternHint')}
        </p>
      </div>
      <div className="grid gap-1" aria-live="polite">
        <span className="text-sm font-medium">{t('format.preview')}</span>
        <ul className="flex flex-wrap gap-2 text-sm tabular-nums">
          {previewValues(sample).map((v, i) => (
            <li key={i} className="rounded-md bg-muted px-2 py-1">
              {fmt(v)}
            </li>
          ))}
        </ul>
      </div>
    </fieldset>
  )
}

/** Renames columns for one chart; an empty field keeps the model's label. */
export function ColumnNames({
  columns,
  labels,
  onChange,
}: {
  columns: readonly ResultColumn[]
  labels: Record<string, string>
  onChange: (next: Record<string, string>) => void
}) {
  const { t } = useTranslation()
  return (
    <fieldset className="grid gap-3 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{t('format.names')}</legend>
      <div className="grid gap-3 sm:grid-cols-2">
        {columns.map((c) => (
          <div key={c.name} className="grid gap-1">
            <Label htmlFor={`name-${c.name}`}>{c.label ?? c.name}</Label>
            <Input
              id={`name-${c.name}`}
              placeholder={c.label ?? c.name}
              value={labels[c.name] ?? ''}
              onChange={(e) => {
                const rest = Object.fromEntries(
                  Object.entries(labels).filter(([k]) => k !== c.name),
                )
                onChange(e.target.value ? { ...rest, [c.name]: e.target.value } : rest)
              }}
            />
          </div>
        ))}
      </div>
    </fieldset>
  )
}
