// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Plus, Trash2 } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { defaultLocale } from '@/viz/i18n'
import { formatWithPattern } from '@/viz/pattern'

import type { ReportElement, StyleRule } from './model'

/** One-tap number formats for report fields; `custom` opens a pattern box. */
const REPORT_FORMATS = [
  { id: 'auto', pattern: '' },
  { id: 'integer', pattern: '#,##0' },
  { id: 'decimals2', pattern: '#,##0.00' },
  { id: 'percent0', pattern: '0%' },
  { id: 'percent1', pattern: '0.0%' },
  { id: 'redNegative', pattern: '#,##0;[Red]-#,##0' },
  { id: 'brackets', pattern: '#,##0;[Red](#,##0)' },
  { id: 'thousands', pattern: '#,##0,"k"' },
  { id: 'millions', pattern: '0.0,,"M"' },
] as const

const SIDES = ['l', 't', 'r', 'b'] as const

function formatId(pattern: string | undefined): string {
  if (!pattern) return 'auto'
  return REPORT_FORMATS.find((f) => f.pattern === pattern)?.id ?? 'custom'
}

function ColourField({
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
      <Label htmlFor={id} className="text-xs">
        {label}
      </Label>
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
            {t('reports.style.clear')}
          </Button>
        )}
      </div>
    </div>
  )
}

/** Number format, font, colours, borders and conditional rules of one element. */
export function ElementStyleFields({
  element,
  numeric,
  onPatch,
}: {
  element: ReportElement
  numeric: boolean
  onPatch: (p: Partial<ReportElement>) => void
}) {
  const { t } = useTranslation()
  const fmtId = useId()
  const patId = useId()
  const fontId = useId()
  const id = formatId(element.format)
  const custom = id === 'custom' || element.format === ''
  const preview = element.format
    ? formatWithPattern(-1234.567, element.format, defaultLocale())
    : undefined
  const invalid = Boolean(element.format) && !preview
  const border = element.border ?? ''
  const rules = element.rules ?? []
  const setRule = (i: number, patch: Partial<StyleRule>) => {
    onPatch({ rules: rules.map((r, j) => (j === i ? { ...r, ...patch } : r)) })
  }
  if (element.type === 'line' || element.type === 'box') {
    return (
      <div className="grid grid-cols-2 gap-2">
        <ColourField
          label={t('reports.style.borderColour')}
          value={element.borderColour}
          onChange={(borderColour) => {
            onPatch({ borderColour })
          }}
        />
        {element.type === 'box' && (
          <ColourField
            label={t('reports.style.fill')}
            value={element.fill}
            onChange={(fill) => {
              onPatch({ fill })
            }}
          />
        )}
      </div>
    )
  }
  return (
    <>
      {numeric && (
        <div className="grid gap-2">
          <div className="grid gap-1">
            <Label htmlFor={fmtId} className="text-xs">
              {t('reports.style.format')}
            </Label>
            <NativeSelect
              id={fmtId}
              className="h-11"
              value={custom && !element.format ? 'auto' : id}
              onChange={(e) => {
                const v = e.target.value
                if (v === 'custom')
                  onPatch({ format: (element.format ?? '') === '' ? '0.00' : element.format })
                else onPatch({ format: REPORT_FORMATS.find((f) => f.id === v)?.pattern ?? '' })
              }}
            >
              {REPORT_FORMATS.map((f) => (
                <option key={f.id} value={f.id}>
                  {t(`reports.style.formats.${f.id}`)}
                </option>
              ))}
              <option value="custom">{t('reports.style.formats.custom')}</option>
            </NativeSelect>
          </div>
          {id === 'custom' && (
            <div className="grid gap-1">
              <Label htmlFor={patId} className="text-xs">
                {t('reports.style.pattern')}
              </Label>
              <Input
                id={patId}
                className="h-11 font-mono"
                value={element.format ?? ''}
                aria-invalid={invalid}
                onChange={(e) => {
                  onPatch({ format: e.target.value })
                }}
              />
              <p className={invalid ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>
                {invalid
                  ? t('reports.style.patternInvalid')
                  : t('reports.style.patternExample', { example: preview?.text ?? '' })}
              </p>
            </div>
          )}
        </div>
      )}
      <div className="grid grid-cols-2 gap-2">
        <div className="grid gap-1">
          <Label htmlFor={fontId} className="text-xs">
            {t('reports.style.font')}
          </Label>
          <NativeSelect
            id={fontId}
            className="h-11"
            value={element.font ?? 'sans'}
            onChange={(e) => {
              onPatch({ font: e.target.value as NonNullable<ReportElement['font']> })
            }}
          >
            {(['sans', 'serif', 'mono'] as const).map((f) => (
              <option key={f} value={f}>
                {t(`reports.style.fonts.${f}`)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <label className="flex min-h-11 items-center gap-2 self-end text-sm">
          <input
            type="checkbox"
            className="size-5"
            checked={element.italic ?? false}
            onChange={(e) => {
              onPatch({ italic: e.target.checked })
            }}
          />
          {t('reports.style.italic')}
        </label>
      </div>
      <div className="grid grid-cols-2 gap-2">
        <ColourField
          label={t('reports.style.colour')}
          value={element.colour}
          onChange={(colour) => {
            onPatch({ colour })
          }}
        />
        <ColourField
          label={t('reports.style.fill')}
          value={element.fill}
          onChange={(fill) => {
            onPatch({ fill })
          }}
        />
      </div>
      <fieldset className="grid gap-1">
        <legend className="text-xs font-medium">{t('reports.style.border')}</legend>
        <div className="flex flex-wrap gap-x-4">
          {SIDES.map((s) => (
            <label key={s} className="flex min-h-11 items-center gap-2 text-sm">
              <input
                type="checkbox"
                className="size-5"
                checked={border.includes(s)}
                onChange={(e) => {
                  const next = SIDES.filter((x) =>
                    x === s ? e.target.checked : border.includes(x),
                  )
                  onPatch({ border: next.join('') })
                }}
              />
              {t(`reports.style.sides.${s}`)}
            </label>
          ))}
        </div>
        {border && (
          <ColourField
            label={t('reports.style.borderColour')}
            value={element.borderColour}
            onChange={(borderColour) => {
              onPatch({ borderColour })
            }}
          />
        )}
      </fieldset>
      <fieldset className="grid gap-2">
        <legend className="text-xs font-medium">{t('reports.style.rules')}</legend>
        {rules.map((r, i) => (
          <div key={i} className="grid gap-2 rounded-md border p-2">
            <div className="grid gap-1">
              <Label className="text-xs" htmlFor={`${patId}-r${String(i)}`}>
                {t('reports.style.ruleIf')}
              </Label>
              <Input
                id={`${patId}-r${String(i)}`}
                className="h-11 font-mono"
                value={r.if}
                placeholder="[amount] > 1000"
                onChange={(e) => {
                  setRule(i, { if: e.target.value })
                }}
              />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <ColourField
                label={t('reports.style.colour')}
                value={r.colour}
                onChange={(colour) => {
                  setRule(i, { colour })
                }}
              />
              <ColourField
                label={t('reports.style.fill')}
                value={r.fill}
                onChange={(fill) => {
                  setRule(i, { fill })
                }}
              />
            </div>
            <label className="flex min-h-11 items-center gap-2 text-sm">
              <input
                type="checkbox"
                className="size-5"
                checked={r.bold ?? false}
                onChange={(e) => {
                  setRule(i, { bold: e.target.checked })
                }}
              />
              {t('reports.props.bold')}
            </label>
            <Button
              type="button"
              variant="outline"
              className="min-h-11"
              onClick={() => {
                onPatch({ rules: rules.filter((_, j) => j !== i) })
              }}
            >
              <Trash2 aria-hidden="true" />
              {t('reports.style.removeRule')}
            </Button>
          </div>
        ))}
        <Button
          type="button"
          variant="outline"
          className="min-h-11"
          onClick={() => {
            onPatch({ rules: [...rules, { if: '', fill: '#fde68a' }] })
          }}
        >
          <Plus aria-hidden="true" />
          {t('reports.style.addRule')}
        </Button>
      </fieldset>
    </>
  )
}
