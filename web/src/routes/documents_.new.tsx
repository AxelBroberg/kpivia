// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, Navigate, useNavigate } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { questionQueryOptions } from '@/api/content'
import { createDocument } from '@/api/documents'
import { documentFromQuestion } from '@/components/document/question'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'

interface NewSearch {
  fromQuestion?: string
}

export const Route = createFileRoute('/documents_/new')({
  validateSearch: (search: Record<string, unknown>): NewSearch =>
    typeof search.fromQuestion === 'string' && search.fromQuestion !== ''
      ? { fromQuestion: search.fromQuestion }
      : {},
  loader: () => ensureSections('documents'),
  component: NewDocumentPage,
})

/** `/documents/new?fromQuestion=<id>`: a one-query document made from a saved question. */
function NewDocumentPage() {
  const { fromQuestion } = Route.useSearch()
  if (!fromQuestion) return <Navigate to="/documents" replace />
  return <FromQuestion questionId={fromQuestion} />
}

function FromQuestion({ questionId }: { questionId: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [failed, setFailed] = useState(false)
  // Strict mode runs effects twice: one document per visit.
  const started = useRef(false)

  useEffect(() => {
    if (started.current) return
    started.current = true
    void (async () => {
      try {
        const question = await queryClient.query(questionQueryOptions(questionId))
        const definition = documentFromQuestion(question)
        if (!definition) throw new Error('no query')
        const created = await createDocument(
          t('documents.fromQuestion.name', { name: question.name }).slice(0, 200),
          definition,
        )
        await queryClient.invalidateQueries({ queryKey: ['content', 'document'] })
        await navigate({
          to: '/documents/$documentId',
          params: { documentId: created.id },
          replace: true,
        })
      } catch {
        setFailed(true)
      }
    })()
  }, [questionId, queryClient, navigate, t])

  if (failed) {
    return (
      <div className="grid justify-items-start gap-3">
        <p role="alert" className="text-sm text-destructive">
          {t('documents.fromQuestion.error')}
        </p>
        <Button asChild variant="outline">
          <Link to="/documents">{t('documents.fromQuestion.back')}</Link>
        </Button>
      </div>
    )
  }
  return (
    <div className="grid gap-3">
      <p role="status" className="text-sm text-muted-foreground">
        {t('documents.fromQuestion.creating')}
      </p>
      <Skeleton className="h-40 w-full" />
    </div>
  )
}
