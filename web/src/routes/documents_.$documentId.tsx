// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { myPermissionsQueryOptions } from '@/api/access'
import { documentQueryOptions } from '@/api/documents'
import { DocumentEditor } from '@/components/document/editor'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/documents_/$documentId')({
  validateSearch: (search: Record<string, unknown>): { mode?: 'read' } =>
    search.mode === 'read' ? { mode: 'read' } : {},
  loader: () => ensureSections('documents', 'format', 'reports'),
  component: DocumentPage,
})

function DocumentPage() {
  const { t } = useTranslation()
  const { documentId } = Route.useParams()
  const { mode } = Route.useSearch()
  const doc = useQuery(documentQueryOptions(documentId))
  // Known before the editor opens, so a viewer never sees editing controls flash.
  const permissions = useQuery(myPermissionsQueryOptions)
  if (doc.isPending || permissions.isPending) return <Skeleton className="h-96 w-full" />
  if (doc.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {t('documents.loadError')}
      </p>
    )
  }
  return (
    <DocumentEditor
      key={`${doc.data.id}:${String(doc.data.version)}`}
      document={doc.data}
      initialMode={mode}
    />
  )
}
