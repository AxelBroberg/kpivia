// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useQueries } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { questionRunOptions } from '@/api/dashboards'
import { Button } from '@/components/ui/button'
import { useExtractRefresh } from '@/components/explore/use-extract-refresh'

import type { DashboardFilter, FilterValues } from './filters'
import type { DashboardDefinition } from './model'
import type { DashboardParameter, ParameterValues } from './parameters'

/** "Data as of <oldest extract-backed tile>" for the header, plus a refresh action. */
export function DashboardFreshness({
  dashboardId,
  cards,
  filters,
  values,
  parameters = [],
  parameterValues = {},
}: {
  /** The saved dashboard: tiles then run on the server, as in the canvas. */
  dashboardId?: string
  cards: DashboardDefinition['cards']
  filters: readonly DashboardFilter[]
  values: FilterValues
  parameters?: readonly DashboardParameter[]
  parameterValues?: ParameterValues
}) {
  const { t } = useTranslation()
  const { denied, pending, refresh } = useExtractRefresh()
  const questionCards = [
    ...new Map(
      cards.flatMap((c) =>
        c.type === 'question' && c.questionId
          ? [[dashboardId ? c.id : c.questionId, c] as const]
          : [],
      ),
    ).values(),
  ]
  // Same keys as the tiles, so these share the tiles' requests.
  const runs = useQueries({
    queries: questionCards.map((c) =>
      questionRunOptions(
        c.questionId ?? '',
        filters,
        values,
        parameters,
        parameterValues,
        dashboardId ? { dashboardId, cardId: c.id } : undefined,
      ),
    ),
  })
  const extracts = new Map<string, number>()
  let oldest: number | undefined
  for (const run of runs) {
    const f = run.data?.result.freshness
    if (f?.mode !== 'extract') continue
    const at = f.refreshedAt ? Date.parse(f.refreshedAt) : Number.NaN
    if (!Number.isNaN(at)) oldest = oldest === undefined ? at : Math.min(oldest, at)
    if (f.extractId) extracts.set(f.extractId, at)
  }
  if (extracts.size === 0 && oldest === undefined) return null
  return (
    <div className="flex items-center gap-1 text-sm text-muted-foreground">
      {oldest !== undefined && (
        <span role="status">
          {t('extracts.dataAsOf', { when: new Date(oldest).toLocaleString(defaultLocale()) })}
        </span>
      )}
      {extracts.size > 0 && !denied && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={pending}
          onClick={() => {
            refresh([...extracts.keys()])
          }}
        >
          <RefreshCw aria-hidden="true" />
          {t('extracts.refreshData')}
        </Button>
      )}
    </div>
  )
}
