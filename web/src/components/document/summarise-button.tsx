// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * "Summarise" button of the document toolbar. Only shown when an administrator
 * has turned on the AI assistant AND allowed it to see data rows. The server runs
 * the document's saved queries as the viewer (so row and column policies apply),
 * and sends up to 50 rows of each to the provider; the dialog says so before
 * anything is sent.
 */

import { useMutation, useQuery } from '@tanstack/react-query'
import { Loader2, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { aiStatusQueryOptions, explainAiResults } from '@/api/ai'
import { FormError } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type { DocumentDefinition } from './model'
import { summaryItems } from './summary-items'

export function SummariseButton({
  name,
  definition,
}: {
  name: string
  definition: DocumentDefinition
}) {
  const { t } = useTranslation()
  const status = useQuery(aiStatusQueryOptions)
  const [open, setOpen] = useState(false)
  const items = summaryItems(definition)
  const run = useMutation({ mutationFn: () => explainAiResults(name, items) })

  if (!status.data?.enabled || status.data.dataSharing !== true) return null
  return (
    <>
      <Button
        variant="outline"
        className="min-h-11 min-w-11"
        disabled={items.length === 0}
        onClick={() => {
          run.reset()
          setOpen(true)
        }}
      >
        <Sparkles aria-hidden="true" />
        <span className="max-xl:sr-only">{t('documents.summary.button')}</span>
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('documents.summary.title')}</DialogTitle>
            <DialogDescription>
              {t('documents.summary.privacy', { provider: status.data.provider ?? '' })}
            </DialogDescription>
          </DialogHeader>
          {run.isError && <FormError error={run.error} />}
          {run.isSuccess && (
            <div role="status" className="grid gap-2 text-sm">
              <p className="whitespace-pre-line">{run.data.summary}</p>
              <p className="text-xs text-muted-foreground">{t('documents.summary.unverified')}</p>
            </div>
          )}
          <DialogFooter>
            <Button
              disabled={run.isPending}
              onClick={() => {
                run.mutate()
              }}
            >
              {run.isPending && <Loader2 aria-hidden="true" className="animate-spin" />}
              {run.isPending ? t('documents.summary.working') : t('documents.summary.run')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
