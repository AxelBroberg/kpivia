// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useEffect } from 'react'
import { type UseQueryOptions, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import { type PublicLinkRef, publicCardRunOptions } from '@/api/public-links'
import {
  type CardRef,
  type QuestionRun,
  questionRunOptions,
  questionViewOptions,
} from '@/api/dashboards'
import type {
  CrossFilterSource,
  DashboardFilter,
  FilterValues,
} from '@/components/dashboard/filters'
import type { DashboardParameter, ParameterValues } from '@/components/dashboard/parameters'
import { FreshnessBadge } from '@/components/explore/freshness-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { isDefaultView, useOfflineRecorder } from './offline-context'
import { Visualization } from '@/viz'

/** The body of a question card: runs the question as the viewer and draws it. */
export function QuestionCardBody({
  questionId,
  label,
  height,
  filters,
  values,
  parameters = [],
  parameterValues = {},
  stored = false,
  card,
  publicLink,
  onCrossFilter,
}: {
  questionId: string
  /** The card of a saved dashboard: the server runs its question (no query rights needed). */
  card?: CardRef
  /** The card's title; names a table for assistive technology. */
  label?: string
  height: number
  filters: readonly DashboardFilter[]
  values: FilterValues
  parameters?: readonly DashboardParameter[]
  parameterValues?: ParameterValues
  /** Run the stored question through its own endpoint (no filters apply). */
  stored?: boolean
  /** The card of a publicly linked dashboard: the server runs it as the link's creator. */
  publicLink?: PublicLinkRef
  /** Called with the dimension and the clicked mark; set on read-only dashboards. */
  onCrossFilter?: (source: CrossFilterSource, mark: string) => void
}) {
  const { t } = useTranslation()
  const run = useQuery<QuestionRun>(
    (publicLink && card
      ? publicCardRunOptions(publicLink, card.cardId, filters, values, parameters, parameterValues)
      : stored
        ? questionViewOptions(questionId)
        : questionRunOptions(
            questionId,
            filters,
            values,
            parameters,
            parameterValues,
            card,
          )) as UseQueryOptions<QuestionRun>,
  )

  // Hand the result to the offline copy (when allowed, for the default view only).
  const recorder = useOfflineRecorder()
  const data = run.data
  const keep =
    card && recorder && data && isDefaultView(filters, values, parameters, parameterValues)
  useEffect(() => {
    if (keep) recorder.record(card.cardId, data)
  }, [keep, recorder, card, data])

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
  const freshness = run.data.result.freshness
  const asOf = freshness?.mode === 'extract'
  return (
    <div className="flex h-full flex-col">
      {asOf && (
        <div className="flex justify-end pb-1">
          <FreshnessBadge freshness={freshness} />
        </div>
      )}
      <Visualization
        result={run.data.result}
        type={run.data.type}
        tableToggle={run.data.type !== 'kpi'}
        settings={settings}
        height={asOf ? Math.max(height - 28, 40) : height}
        onMarkClick={
          onCrossFilter && run.data.breakdown
            ? (m) => {
                if (run.data.breakdown) onCrossFilter(run.data.breakdown, m.name)
              }
            : undefined
        }
      />
    </div>
  )
}
