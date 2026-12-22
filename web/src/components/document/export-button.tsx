// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery } from '@tanstack/react-query'
import { FileDown, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { myPermissionsQueryOptions } from '@/api/access'
import { exportDocumentPdf } from '@/api/documents'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

import { downloadBlob, exportPrompts, pdfFileName } from './export-pdf'
import type { Answers, DocumentPrompt } from './prompts'

interface Props {
  documentId: string
  documentName: string
  reportId: string
  reportName: string
  prompts: readonly DocumentPrompt[]
  answers: Answers
  /** The viewer's answers to the page filters of this tab, as the server takes them. */
  pageFilters?: { id: string; values: (string | number | boolean)[] }[]
  /** The prompts have been answered, so the export has what it needs. */
  ready: boolean
  /** The open document has changes that are not saved: the PDF prints the saved version. */
  dirty: boolean
  /** Saves the document; absent when the viewer may not. */
  onSave?: (() => Promise<unknown>) | undefined
}

/**
 * Downloads the active report tab as a PDF. The server prints the SAVED
 * document with the viewer's own data access; only the tab and the prompt
 * answers are sent. Shown to people who may download (export.download).
 */
export function ExportPdfButton({
  documentId,
  documentName,
  reportId,
  reportName,
  prompts,
  answers,
  pageFilters,
  ready,
  dirty,
  onSave,
}: Props) {
  const { t } = useTranslation()
  const perms = useQuery(myPermissionsQueryOptions)
  const [asking, setAsking] = useState(false)
  const run = useMutation({
    mutationFn: async (save: boolean) => {
      // The server prints the saved document, so unsaved work has to be saved first.
      if (save) await onSave?.()
      const blob = await exportDocumentPdf(
        documentId,
        reportId,
        exportPrompts(prompts, answers),
        undefined,
        pageFilters,
      )
      downloadBlob(blob, pdfFileName(documentName, reportName))
    },
    onSuccess: () => {
      toast.success(t('documents.print.done'))
    },
    onError: (error: unknown) => {
      const detail = error instanceof Error && error.message ? ` ${error.message}` : ''
      toast.error(`${t('documents.print.error')}${detail}`)
    },
  })
  if (perms.data?.includes('export.download') !== true) return null
  const trigger = (
    <Button
      variant="outline"
      className="min-h-11 min-w-11"
      disabled={!ready || run.isPending || reportId === ''}
      aria-busy={run.isPending}
      title={dirty ? t('documents.print.unsaved') : t('documents.print.exportHint')}
      onClick={() => {
        if (dirty && onSave) setAsking(true)
        else run.mutate(false)
      }}
    >
      {run.isPending ? (
        <Loader2 aria-hidden="true" className="animate-spin" />
      ) : (
        <FileDown aria-hidden="true" />
      )}
      {run.isPending ? t('documents.print.exporting') : t('documents.print.export')}
    </Button>
  )
  return (
    <>
      {trigger}
      <Dialog open={asking} onOpenChange={setAsking}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('documents.print.saveFirstTitle')}</DialogTitle>
            <DialogDescription>{t('documents.print.saveFirst')}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              className="min-h-11"
              onClick={() => {
                setAsking(false)
              }}
            >
              {t('documents.print.cancel')}
            </Button>
            <Button
              className="min-h-11"
              onClick={() => {
                setAsking(false)
                run.mutate(true)
              }}
            >
              {t('documents.print.saveAndExport')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
