// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery } from '@tanstack/react-query'
import { FileDown, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { myPermissionsQueryOptions } from '@/api/access'
import { exportDocumentPdf } from '@/api/documents'
import { Button } from '@/components/ui/button'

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
}: Props) {
  const { t } = useTranslation()
  const perms = useQuery(myPermissionsQueryOptions)
  const run = useMutation({
    mutationFn: async () => {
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
  return (
    <Button
      variant="outline"
      className="min-h-11 min-w-11"
      disabled={!ready || run.isPending || reportId === ''}
      aria-busy={run.isPending}
      title={dirty ? t('documents.print.unsaved') : t('documents.print.exportHint')}
      onClick={() => {
        run.mutate()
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
}
