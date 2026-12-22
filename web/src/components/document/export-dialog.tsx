// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { exportDocument, previewDocumentExport, type ExportRequest } from '@/api/documents'
import { PreviewPageView } from '@/components/reports/preview'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

import { downloadBlob, exportFileName, exportPrompts, type ExportFormat } from './export-pdf'
import type { DocumentDefinition } from './model'
import { printValid, readPrint, writePrint, type PrintSettings } from './print'
import { PrintFields } from './print-fields'
import type { Answers, DocumentPrompt } from './prompts'

export interface ExportDialogProps {
  documentId: string
  documentName: string
  definition: DocumentDefinition
  /** The tab that is open: selected from the start, and the one page filters were answered on. */
  reportId: string
  prompts: readonly DocumentPrompt[]
  answers: Answers
  pageFilters?: { id: string; values: (string | number | boolean)[] }[] | undefined
  /** There are unsaved changes; the server exports the saved document. */
  dirty: boolean
  /** Saves the document, with the given definition if one is passed; absent when not allowed. */
  onSave?: ((definition?: DocumentDefinition) => Promise<unknown>) | undefined
  onClose: () => void
}

/** The tables and charts of a tab, named after their queries. */
function dataBlocks(definition: DocumentDefinition, reportIds: readonly string[]) {
  const used = new Map<string, number>()
  return definition.reports
    .filter((r) => reportIds.includes(r.id))
    .flatMap((r) => r.blocks)
    .filter((b) => (b.type === 'table' || b.type === 'chart') && b.queryId)
    .map((b) => {
      const name = definition.queries.find((q) => q.id === b.queryId)?.name ?? b.id
      const n = (used.get(name) ?? 0) + 1
      used.set(name, n)
      return { id: b.id, name: n > 1 ? `${name} (${String(n)})` : name }
    })
}

function Check({
  label,
  checked,
  onChange,
}: {
  label: string
  checked: boolean
  onChange: (next: boolean) => void
}) {
  return (
    <label className="flex min-h-11 items-center gap-2 text-sm">
      <input
        type="checkbox"
        className="size-5"
        checked={checked}
        onChange={(e) => {
          onChange(e.target.checked)
        }}
      />
      {label}
    </label>
  )
}

/**
 * One window for every export. The defaults are the open tab as a PDF with its
 * page setup, so downloading is one press; the preview is the server's own
 * layout of the same request.
 */
export function ExportDialog({
  documentId,
  documentName,
  definition,
  reportId,
  prompts,
  answers,
  pageFilters,
  dirty,
  onSave,
  onClose,
}: ExportDialogProps) {
  const { t } = useTranslation()
  const active = definition.reports.find((r) => r.id === reportId)
  const [format, setFormat] = useState<ExportFormat>('pdf')
  const [tabs, setTabs] = useState<string[]>([reportId])
  const [left, setLeft] = useState<string[]>([])
  // Undefined until the person changes it: each tab then prints with its own page setup.
  const [setup, setSetup] = useState<PrintSettings>()
  const [keep, setKeep] = useState(false)
  const reportIds = definition.reports.map((r) => r.id).filter((id) => tabs.includes(id))
  const blocks = dataBlocks(definition, reportIds)
  const chosen = blocks.filter((b) => !left.includes(b.id))
  const valid = setup === undefined || printValid(setup)
  // The server has only the saved document, so unsaved work is saved first.
  const unsaved = dirty && onSave !== undefined

  const request = (): ExportRequest => {
    const given = exportPrompts(prompts, answers)
    return {
      reportId: reportIds[0] ?? reportId,
      reportIds,
      format,
      ...(given.length > 0 ? { prompts: given } : {}),
      ...(pageFilters && pageFilters.length > 0 ? { pageFilters } : {}),
      ...(format === 'pdf' && setup ? { setup: writePrint(setup) } : {}),
      ...(format !== 'pdf' && chosen.length < blocks.length
        ? { blockIds: chosen.map((b) => b.id) }
        : {}),
    }
  }

  const preview = useQuery({
    queryKey: ['export-preview', documentId, format === 'pdf' ? request() : null],
    queryFn: ({ signal }) => previewDocumentExport(documentId, request(), signal),
    enabled: format === 'pdf' && !dirty && valid && reportIds.length > 0,
    placeholderData: keepPreviousData,
    retry: false,
    gcTime: 0,
  })

  const save = useMutation({
    mutationFn: async () => {
      await onSave?.()
    },
  })
  const download = useMutation({
    mutationFn: async () => {
      const body = request()
      if (unsaved || (keep && setup)) {
        let next: DocumentDefinition | undefined
        if (keep && setup) {
          next = {
            ...definition,
            reports: definition.reports.map((r) =>
              reportIds.includes(r.id) ? { ...r, print: writePrint(setup, r.print) } : r,
            ),
          }
        }
        await onSave?.(next)
      }
      const blob = await exportDocument(documentId, body)
      const tab =
        reportIds.length === 1
          ? (definition.reports.find((r) => r.id === reportIds[0])?.name ?? '')
          : ''
      downloadBlob(blob, exportFileName(documentName, tab, format))
    },
    onSuccess: () => {
      toast.success(t('documents.export.done'))
      onClose()
    },
    onError: (error: unknown) => {
      const detail = error instanceof Error && error.message ? ` ${error.message}` : ''
      toast.error(`${t('documents.export.error')}${detail}`)
    },
  })

  const nothing = reportIds.length === 0 || (format !== 'pdf' && chosen.length === 0)

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent
        className={`max-h-[90dvh] overflow-y-auto ${format === 'pdf' ? 'sm:max-w-5xl' : 'sm:max-w-md'}`}
      >
        <DialogHeader>
          <DialogTitle>{t('documents.export.title', { name: documentName })}</DialogTitle>
          <DialogDescription>{t('documents.export.intro')}</DialogDescription>
        </DialogHeader>
        <div className={format === 'pdf' ? 'grid gap-4 md:grid-cols-[18rem_1fr]' : 'grid gap-4'}>
          <div className="grid content-start gap-4">
            <fieldset className="flex gap-1">
              <legend className="mb-1 text-sm font-medium">{t('documents.export.format')}</legend>
              {(['pdf', 'xlsx', 'csv'] as const).map((f) => (
                <Button
                  key={f}
                  variant={format === f ? 'default' : 'outline'}
                  className="min-h-11 flex-1"
                  aria-pressed={format === f}
                  onClick={() => {
                    setFormat(f)
                  }}
                >
                  {t(`documents.export.name_${f}`)}
                </Button>
              ))}
            </fieldset>
            {definition.reports.length > 1 && (
              <fieldset>
                <legend className="text-sm font-medium">{t('documents.export.tabs')}</legend>
                {definition.reports.map((r) => (
                  <Check
                    key={r.id}
                    label={r.name}
                    checked={tabs.includes(r.id)}
                    onChange={(on) => {
                      setTabs(on ? [...tabs, r.id] : tabs.filter((id) => id !== r.id))
                    }}
                  />
                ))}
              </fieldset>
            )}
            {format === 'pdf' ? (
              <>
                <PrintFields value={setup ?? readPrint(active?.print)} onChange={setSetup} />
                {setup && onSave && (
                  <Check label={t('documents.export.keep')} checked={keep} onChange={setKeep} />
                )}
              </>
            ) : (
              <fieldset>
                <legend className="text-sm font-medium">{t('documents.export.tables')}</legend>
                {blocks.length === 0 && (
                  <p className="text-sm text-muted-foreground">{t('documents.export.noTables')}</p>
                )}
                {blocks.map((b) => (
                  <Check
                    key={b.id}
                    label={b.name}
                    checked={!left.includes(b.id)}
                    onChange={(on) => {
                      setLeft(on ? left.filter((id) => id !== b.id) : [...left, b.id])
                    }}
                  />
                ))}
                {format === 'csv' && chosen.length > 1 && (
                  <p role="status" className="text-sm text-muted-foreground">
                    {t('documents.export.oneTable')}
                  </p>
                )}
              </fieldset>
            )}
          </div>
          {format === 'pdf' && (
            <section
              aria-label={t('documents.export.preview')}
              aria-busy={preview.isFetching}
              className="max-h-[65dvh] min-h-64 overflow-auto rounded-lg border bg-muted/40 p-3"
            >
              {dirty ? (
                <div className="grid justify-items-start gap-3 text-sm">
                  <p>{t('documents.export.unsaved')}</p>
                  {onSave && (
                    <Button
                      className="min-h-11"
                      disabled={save.isPending}
                      onClick={() => {
                        save.mutate()
                      }}
                    >
                      {t('documents.export.saveToPreview')}
                    </Button>
                  )}
                </div>
              ) : preview.isError ? (
                <p role="alert" className="text-sm text-destructive">
                  {preview.error.message}
                </p>
              ) : !preview.data ? (
                <p role="status" className="flex items-center gap-2 text-sm">
                  <Loader2 aria-hidden="true" className="animate-spin" />
                  {t('documents.export.previewing')}
                </p>
              ) : (
                <div className="grid justify-items-center gap-3">
                  {preview.data.pages.map((page, i) => (
                    <PreviewPageView
                      key={`${String(page.number)}-${String(i)}`}
                      page={page}
                      scale={2}
                    />
                  ))}
                  {preview.data.truncated && (
                    <p role="status" className="text-xs text-muted-foreground">
                      {t('documents.export.previewTruncated')}
                    </p>
                  )}
                </div>
              )}
            </section>
          )}
        </div>
        <DialogFooter>
          <Button variant="outline" className="min-h-11" onClick={onClose}>
            {t('documents.print.cancel')}
          </Button>
          <Button
            className="min-h-11"
            disabled={
              !valid || nothing || (format === 'csv' && chosen.length > 1) || download.isPending
            }
            aria-busy={download.isPending}
            onClick={() => {
              download.mutate()
            }}
          >
            {download.isPending && <Loader2 aria-hidden="true" className="animate-spin" />}
            {unsaved ? t('documents.print.saveAndExport') : t('documents.export.download')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
