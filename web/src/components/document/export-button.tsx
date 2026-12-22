// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { FileDown } from 'lucide-react'
import { lazy, Suspense, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { myPermissionsQueryOptions } from '@/api/access'
import { Button } from '@/components/ui/button'

import type { ExportDialogProps } from './export-dialog'

const ExportDialog = lazy(() =>
  import('./export-dialog').then((m) => ({ default: m.ExportDialog })),
)

/**
 * Opens the export window of the document: PDF with a preview, or the data as
 * Excel or CSV. Shown to people who may download (export.download).
 */
export function ExportButton({
  ready,
  ...props
}: Omit<ExportDialogProps, 'onClose'> & { ready: boolean }) {
  const { t } = useTranslation()
  const perms = useQuery(myPermissionsQueryOptions)
  const [open, setOpen] = useState(false)
  if (perms.data?.includes('export.download') !== true) return null
  return (
    <>
      <Button
        variant="outline"
        className="min-h-11 min-w-11"
        disabled={!ready || props.reportId === ''}
        onClick={() => {
          setOpen(true)
        }}
      >
        <FileDown aria-hidden="true" />
        {t('documents.export.button')}
      </Button>
      {open && (
        <Suspense fallback={null}>
          <ExportDialog
            {...props}
            onClose={() => {
              setOpen(false)
            }}
          />
        </Suspense>
      )}
    </>
  )
}
