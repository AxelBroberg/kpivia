// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import {
  MAX_MARGIN,
  MAX_PRINT_TEXT,
  PAGE_SIZES,
  printValid,
  readPrint,
  type Margins,
  type Orientation,
  type PageSize,
  type PrintSettings,
} from './print'

interface Props {
  /** The report's stored print object. */
  print: Record<string, unknown> | undefined
  reportName: string
  onApply: (settings: PrintSettings) => void
  onClose: () => void
}

const SIDES: (keyof Margins)[] = ['top', 'right', 'bottom', 'left']

/** Page size, orientation, margins, header and footer of a report, for the PDF. */
export function PrintSetupDialog({ print, reportName, onApply, onClose }: Props) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<PrintSettings>(() => readPrint(print))
  const valid = printValid(draft)
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('documents.print.setupTitle', { name: reportName })}</DialogTitle>
          <DialogDescription>{t('documents.print.intro')}</DialogDescription>
        </DialogHeader>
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
        <DialogFooter>
          <Button variant="outline" className="min-h-11" onClick={onClose}>
            {t('documents.print.cancel')}
          </Button>
          <Button
            className="min-h-11"
            disabled={!valid}
            onClick={() => {
              onApply(draft)
              onClose()
            }}
          >
            {t('documents.print.apply')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
