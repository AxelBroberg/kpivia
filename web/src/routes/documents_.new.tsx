// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, Navigate, useNavigate } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { questionQueryOptions } from '@/api/content'
import { createDocument } from '@/api/documents'
import { modelQueryOptions, type ModelDefinition } from '@/api/semantic'
import { modelForTable, starterQuery } from '@/components/document/from-table'
import type { DocumentDefinition } from '@/components/document/model'
import { documentFromQuery, documentFromQuestion } from '@/components/document/question'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'

interface NewSearch {
  fromQuestion?: string
  /** A semantic model's id. */
  fromModel?: string
  /** A data source's name, with `table`. */
  fromSource?: string
  table?: string
  /** The table's schema, when the source has schemas. */
  schema?: string
}

const text = (v: unknown) => (typeof v === 'string' && v !== '' ? v : undefined)

export const Route = createFileRoute('/documents_/new')({
  validateSearch: (search: Record<string, unknown>): NewSearch => ({
    fromQuestion: text(search.fromQuestion),
    fromModel: text(search.fromModel),
    fromSource: text(search.fromSource),
    table: text(search.table),
    schema: text(search.schema),
  }),
  loader: () => ensureSections('documents'),
  component: NewDocumentPage,
})

/**
 * `/documents/new` makes a one-query document from a saved question
 * (`?fromQuestion=<id>`), a model (`?fromModel=<id>`) or a table of a data
 * source (`?fromSource=<name>&table=<name>`).
 */
function NewDocumentPage() {
  const { fromQuestion, fromModel, fromSource, table, schema } = Route.useSearch()
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const named = (name: string, definition: DocumentDefinition | undefined) => {
    if (!definition) throw new Error('no query')
    return { name: name.slice(0, 200), definition }
  }
  const fromDefinition = (model: ModelDefinition) => {
    const label = model.label ?? model.name
    return named(label, documentFromQuery(label, starterQuery(model)))
  }

  if (fromQuestion) {
    return (
      <Create
        creating={t('documents.fromQuestion.creating')}
        failed={t('documents.fromQuestion.error')}
        build={async () => {
          const question = await queryClient.query(questionQueryOptions(fromQuestion))
          return named(
            t('documents.fromQuestion.name', { name: question.name }),
            documentFromQuestion(question),
          )
        }}
      />
    )
  }
  const build = fromModel
    ? async () => fromDefinition((await queryClient.query(modelQueryOptions(fromModel))).model)
    : fromSource && table
      ? async () =>
          fromDefinition(
            await modelForTable(queryClient, fromSource, table, t('documents.fromData.rows'), {
              schema,
            }),
          )
      : undefined
  if (!build) return <Navigate to="/documents" replace />
  return (
    <Create
      creating={t('documents.fromData.creating')}
      failed={t('documents.fromData.error')}
      build={build}
    />
  )
}

function Create({
  creating,
  failed: failedText,
  build,
}: {
  creating: string
  failed: string
  build: () => Promise<{ name: string; definition: DocumentDefinition }>
}) {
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
        const { name, definition } = await build()
        const created = await createDocument(name, definition)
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
  }, [build, queryClient, navigate])

  if (failed) {
    return (
      <div className="grid justify-items-start gap-3">
        <p role="alert" className="text-sm text-destructive">
          {failedText}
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
        {creating}
      </p>
      <Skeleton className="h-40 w-full" />
    </div>
  )
}
