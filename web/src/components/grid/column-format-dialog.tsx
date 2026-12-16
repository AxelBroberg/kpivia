// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { FormatPanel } from '@/components/format/format-panel'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type { FormatOptions } from '@/viz/format'
import { defaultLocale } from '@/viz/i18n'
import type { QueryResult } from '@/viz/types'

/** Number format of one grid column, with a live preview from its own values. */
export function ColumnFormatDialog({
  result,
  column,
  value,
  onChange,
  onClose,
}: {
  result: QueryResult
  column: string
  value: FormatOptions | undefined
  onChange: (next: FormatOptions | undefined) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const index = result.columns.findIndex((c) => c.name === column)
  const col = result.columns[index]
  if (!col) return null
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('grid.formatDialog.title', { name: col.name })}</DialogTitle>
          <DialogDescription>{t('grid.formatDialog.hint')}</DialogDescription>
        </DialogHeader>
        <FormatPanel
          column={col}
          sample={result.data[index] ?? []}
          value={value}
          locale={defaultLocale()}
          onChange={onChange}
        />
        <DialogFooter>
          <Button type="button" onClick={onClose}>
            {t('grid.formatDialog.done')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
