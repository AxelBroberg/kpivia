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

import { printValid, readPrint, type PrintSettings } from './print'
import { PrintFields } from './print-fields'

interface Props {
  /** The report's stored print object. */
  print: Record<string, unknown> | undefined
  reportName: string
  onApply: (settings: PrintSettings) => void
  onClose: () => void
}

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
        <PrintFields value={draft} onChange={setDraft} />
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
