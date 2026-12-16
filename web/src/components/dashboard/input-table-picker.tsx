// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { inputTablesOptions } from '@/api/inputs'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

/** Picks one of the input tables the person can see. */
export function InputTablePickerDialog({
  onPick,
  onClose,
}: {
  onPick: (id: string, name: string) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const tables = useQuery(inputTablesOptions())
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('input.pickTable')}</DialogTitle>
          <DialogDescription>{t('input.pickTableHint')}</DialogDescription>
        </DialogHeader>
        {tables.isPending && <p className="text-sm text-muted-foreground">{t('input.loading')}</p>}
        {tables.isError && (
          <p role="alert" className="text-sm">
            {t('dashboards.cardError')}
          </p>
        )}
        {tables.data?.length === 0 && (
          <p className="text-sm text-muted-foreground">{t('input.noTables')}</p>
        )}
        <ul className="grid gap-1">
          {tables.data?.map((tab) => (
            <li key={tab.id}>
              <Button
                variant="ghost"
                className="w-full justify-start"
                onClick={() => {
                  onPick(tab.id, tab.name)
                }}
              >
                {tab.name}
                <span className="ml-2 text-xs text-muted-foreground">{tab.level}</span>
              </Button>
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  )
}
