import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import { questionRunOptions } from '@/api/dashboards'
import type { DashboardFilter, FilterValues } from '@/components/dashboard/filters'
import { Skeleton } from '@/components/ui/skeleton'
import { Visualization } from '@/viz'

/** The body of a question card: runs the question as the viewer and draws it. */
export function QuestionCardBody({
  questionId,
  label,
  height,
  filters,
  values,
}: {
  questionId: string
  /** The card's title; names a table for assistive technology. */
  label?: string
  height: number
  filters: readonly DashboardFilter[]
  values: FilterValues
}) {
  const { t } = useTranslation()
  const run = useQuery(questionRunOptions(questionId, filters, values))

  if (run.isPending) {
    return <Skeleton className="h-full w-full" aria-label={t('dashboards.cardLoading')} />
  }
  if (run.isError) {
    const e = run.error
    const message =
      e instanceof ApiError && (e.status === 403 || e.status === 404)
        ? t('dashboards.cardForbidden')
        : e.message === 'unsupported-question'
          ? t('dashboards.cardUnsupported')
          : t('dashboards.cardError')
    return (
      <p role="alert" className="p-2 text-sm text-muted-foreground">
        {message}
      </p>
    )
  }
  // Several tables on one page need distinct names (a landmark rule).
  const settings =
    run.data.type === 'table' && label
      ? { ...run.data.settings, title: run.data.settings?.title ?? label }
      : run.data.settings
  return (
    <Visualization
      result={run.data.result}
      type={run.data.type}
      settings={settings}
      height={height}
    />
  )
}
