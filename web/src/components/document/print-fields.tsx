// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import {
  MAX_MARGIN,
  MAX_PRINT_TEXT,
  PAGE_SIZES,
  type Margins,
  type Orientation,
  type PageSize,
  type PrintSettings,
} from './print'

const SIDES: (keyof Margins)[] = ['top', 'right', 'bottom', 'left']

/** The fields of a page setup: size, orientation, margins, header and footer. */
export function PrintFields({
  value: draft,
  onChange: setDraft,
}: {
  value: PrintSettings
  onChange: (next: PrintSettings) => void
}) {
  const { t } = useTranslation()
  return (
    <div className="grid gap-4">
      <div className="grid grid-cols-2 gap-3">
        <div className="grid gap-1.5">
          <Label htmlFor="print-size">{t('documents.print.size')}</Label>
          <NativeSelect
            id="print-size"
            value={draft.size}
            onChange={(e) => {
              setDraft({ ...draft, size: e.target.value as PageSize })
            }}
          >
            {PAGE_SIZES.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="print-orientation">{t('documents.print.orientation')}</Label>
          <NativeSelect
            id="print-orientation"
            value={draft.orientation}
            onChange={(e) => {
              setDraft({ ...draft, orientation: e.target.value as Orientation })
            }}
          >
            <option value="portrait">{t('documents.print.portrait')}</option>
            <option value="landscape">{t('documents.print.landscape')}</option>
          </NativeSelect>
        </div>
      </div>
      <fieldset className="grid gap-1.5">
        <legend className="text-sm font-medium">{t('documents.print.margins')}</legend>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {SIDES.map((side) => (
            <div key={side} className="grid gap-1">
              <Label htmlFor={`print-margin-${side}`} className="text-xs font-normal">
                {t(`documents.print.margin_${side}`)}
              </Label>
              <Input
                id={`print-margin-${side}`}
                type="number"
                inputMode="decimal"
                min={0}
                max={MAX_MARGIN}
                step={1}
                className="h-11"
                value={Number.isFinite(draft.margins[side]) ? draft.margins[side] : ''}
                aria-invalid={
                  !(draft.margins[side] >= 0 && draft.margins[side] <= MAX_MARGIN) || undefined
                }
                onChange={(e) => {
                  setDraft({
                    ...draft,
                    margins: {
                      ...draft.margins,
                      [side]: e.target.value === '' ? Number.NaN : Number(e.target.value),
                    },
                  })
                }}
              />
            </div>
          ))}
        </div>
      </fieldset>
      {(['header', 'footer'] as const).map((part) => (
        <div key={part} className="grid gap-1.5">
          <Label htmlFor={`print-${part}`}>{t(`documents.print.${part}`)}</Label>
          <Input
            id={`print-${part}`}
            className="h-11"
            maxLength={MAX_PRINT_TEXT}
            value={draft[part]}
            onChange={(e) => {
              setDraft({ ...draft, [part]: e.target.value })
            }}
          />
        </div>
      ))}
      <p className="text-sm text-muted-foreground">{t('documents.print.tokens')}</p>
    </div>
  )
}
