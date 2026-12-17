// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { ArrowLeft, FileQuestion, FileText, History as HistoryIcon } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ApiError, api, unwrap } from '@/api/client'
import {
  diffQueryOptions,
  formatChangeValue,
  type Question,
  questionQueryOptions,
  type VersionSummary,
  versionsQueryOptions,
} from '@/api/content'
import { QueryError } from '@/components/admin/common'
import { QuestionCardBody } from '@/components/dashboard/question-card'
import { useErrorMessage } from '@/components/auth/hooks'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/questions/$questionId')({
  loader: () => ensureSections('documents'),
  component: QuestionPage,
})

function QuestionPage() {
  const { t } = useTranslation()
  const { questionId } = Route.useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const question = useQuery(questionQueryOptions(questionId))
  const remove = useMutation({
    mutationFn: async () => {
      const result = await api.DELETE('/api/v1/questions/{questionId}', {
        params: { path: { questionId } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      toast.success(t('content.questionDeleted', { name: question.data?.name ?? '' }))
      await queryClient.invalidateQueries({ queryKey: ['content'] })
      await navigate({ to: '/collections' })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  if (question.isPending) return <Skeleton className="h-64 w-full" />
  if (question.isError) {
    if (question.error instanceof ApiError && question.error.status === 404) {
      return (
        <EmptyState
          icon={FileQuestion}
          title={t('content.notFound')}
          action={
            <Button asChild variant="outline">
              <Link to="/collections">{t('content.back')}</Link>
            </Button>
          }
        />
      )
    }
    return (
      <QueryError
        error={question.error}
        icon={FileQuestion}
        title={t('content.questions')}
        permission="content.read"
      />
    )
  }
  const q = question.data
  return (
    <>
      <PageHeader
        title={q.name}
        description={q.description || undefined}
        actions={
          <>
            <Button asChild variant="outline">
              <Link to="/collections" search={q.collectionId ? { c: q.collectionId } : {}}>
                <ArrowLeft aria-hidden="true" />
                {t('content.back')}
              </Link>
            </Button>
            <Button asChild variant="ghost" size="sm">
              <Link to="/documents/new" search={{ fromQuestion: q.id }}>
                <FileText aria-hidden="true" />
                {t('documents.fromQuestion.openAs')}
              </Link>
            </Button>
            <Button
              variant="destructive"
              disabled={remove.isPending}
              onClick={() => {
                if (globalThis.confirm(t('content.deleteQuestionConfirm'))) remove.mutate()
              }}
            >
              {t('content.deleteQuestion')}
            </Button>
          </>
        }
      />
      <div className="grid gap-8 lg:grid-cols-[1fr_22rem]">
        <div className="grid content-start gap-8">
          <section aria-labelledby="result" className="h-80">
            <h2 id="result" className="mb-3 text-sm font-medium text-muted-foreground">
              {t('content.result')}
            </h2>
            <div className="h-[calc(100%-2rem)]">
              <QuestionCardBody
                questionId={q.id}
                label={q.name}
                height={288}
                filters={[]}
                values={{}}
                stored
              />
            </div>
          </section>
          <section aria-labelledby="definition">
            <h2 id="definition" className="mb-3 text-sm font-medium text-muted-foreground">
              {t('content.definition')}
            </h2>
            <Definition question={q} />
          </section>
        </div>
        <History question={q} />
      </div>
    </>
  )
}

function Definition({ question }: { question: Question }) {
  const { t } = useTranslation()
  const def = question.definition
  const text = def.kind === 'sql' ? (def.sql ?? '') : JSON.stringify(def.query ?? {}, null, 2)
  return (
    <div className="rounded-xl border bg-card">
      <div className="border-b px-4 py-2 text-xs font-medium text-muted-foreground">
        {def.kind === 'sql' ? t('content.sqlOn') : t('content.semanticOn')}
      </div>
      <pre className="overflow-x-auto p-4 font-mono text-sm whitespace-pre-wrap">{text}</pre>
    </div>
  )
}

function History({ question }: { question: Question }) {
  const { t } = useTranslation()
  const versions = useQuery(versionsQueryOptions(question.id))
  return (
    <section aria-labelledby="history">
      <h2
        id="history"
        className="mb-3 flex items-center gap-2 text-sm font-medium text-muted-foreground"
      >
        <HistoryIcon aria-hidden="true" className="size-4" />
        {t('content.history')}
      </h2>
      {versions.isPending ? (
        <Skeleton className="h-32 w-full" />
      ) : versions.isError ? (
        <QueryError
          error={versions.error}
          icon={FileQuestion}
          title={t('content.history')}
          permission="content.read"
        />
      ) : (
        <ol className="grid gap-2">
          {versions.data.map((v, i) => (
            <VersionRow
              key={v.version}
              question={question}
              version={v}
              previous={versions.data[i + 1]}
              isCurrent={v.version === question.version}
            />
          ))}
        </ol>
      )}
    </section>
  )
}

function VersionRow({
  question,
  version,
  previous,
  isCurrent,
}: {
  question: Question
  version: VersionSummary
  previous?: VersionSummary
  isCurrent: boolean
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const [showing, setShowing] = useState(false)
  const restore = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST('/api/v1/questions/{questionId}/versions/{version}/restore', {
          params: { path: { questionId: question.id, version: version.version } },
          body: { currentVersion: question.version },
        }),
      ),
    onSuccess: async (updated) => {
      toast.success(
        t('content.restoredToast', { version: version.version, current: updated.version }),
      )
      await queryClient.invalidateQueries({ queryKey: ['content'] })
    },
    onError: (error) =>
      toast.error(
        error instanceof ApiError && error.status === 409
          ? t('content.conflict')
          : errorMessage(error),
      ),
  })
  return (
    <li className="rounded-xl border bg-card p-3 text-sm">
      <div className="flex items-center justify-between gap-2">
        <span className="font-medium">
          {t('content.versionLabel', { version: version.version })}
        </span>
        {isCurrent && <Badge variant="secondary">{t('content.current')}</Badge>}
      </div>
      <p className="mt-1 text-xs text-muted-foreground">
        {new Date(version.createdAt).toLocaleString(defaultLocale())}
        {version.createdBy ? ` · ${t('content.by', { who: version.createdBy.slice(0, 8) })}` : ''}
      </p>
      <p className="mt-1 text-xs">
        {version.restoredFrom
          ? t('content.restored', { version: version.restoredFrom })
          : version.comment || t('content.noComment')}
      </p>
      <div className="mt-2 flex flex-wrap gap-2">
        {previous && (
          <Button
            variant="outline"
            size="sm"
            aria-expanded={showing}
            onClick={() => {
              setShowing((s) => !s)
            }}
          >
            {showing ? t('content.hideChanges') : t('content.showChanges')}
          </Button>
        )}
        {!isCurrent && (
          <Button
            variant="outline"
            size="sm"
            disabled={restore.isPending}
            onClick={() => {
              restore.mutate()
            }}
          >
            {t('content.restore')}
          </Button>
        )}
      </div>
      {showing && previous && (
        <Changes questionId={question.id} from={previous.version} to={version.version} />
      )}
    </li>
  )
}

function Changes({ questionId, from, to }: { questionId: string; from: number; to: number }) {
  const { t } = useTranslation()
  const diff = useQuery(diffQueryOptions(questionId, from, to))
  if (diff.isPending) return <Skeleton className="mt-2 h-12 w-full" />
  if (diff.isError) return null
  return (
    <div className="mt-3 border-t pt-2">
      <p className="mb-1 text-xs font-medium">{t('content.changesFrom', { version: from })}</p>
      {diff.data.length === 0 ? (
        <p className="text-xs text-muted-foreground">{t('content.noChanges')}</p>
      ) : (
        <dl className="grid gap-2 text-xs">
          {diff.data.map((c) => (
            <div key={c.path}>
              <dt className="font-mono text-muted-foreground">{c.path}</dt>
              <dd className="font-mono break-all text-destructive line-through decoration-1">
                {formatChangeValue(c.before)}
              </dd>
              <dd className="font-mono break-all text-success">{formatChangeValue(c.after)}</dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  )
}
