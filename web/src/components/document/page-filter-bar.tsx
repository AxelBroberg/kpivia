// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ListFilter, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import {
  effectiveValues,
  filterName,
  filterSectionNumber,
  valuesSummary,
  type PageFilter,
} from './page-filters'
import type { Answers } from './prompts'

/**
 * The page filters of the shown report tab as a row of chips, each with what it
 * filters on now. In Reading mode the ones with an input control open the
 * answer dialog (fixed ones are shown, not clickable); in Design mode every chip
 * and "+ Filter" open the editor. Targets are at least 44 px for touch.
 */
export function PageFilterBar({
  filters,
  answers,
  design,
  sections = [],
  onOpen,
}: {
  filters: readonly PageFilter[]
  /** The sections of the tab, to say which section a filter is limited to. */
  sections?: readonly { id: string }[]
  answers: Answers
  design: boolean
  onOpen: () => void
}) {
  const { t } = useTranslation()
  if (!design && filters.length === 0) return null
  return (
    <div
      role="group"
      aria-label={t('documents.pageFilters.bar')}
      className="flex shrink-0 flex-wrap items-center gap-1"
    >
      {filters.map((f) => {
        const text = `${t(`builder.op.${f.op}`)} ${
          valuesSummary(effectiveValues(f, answers), f.op === 'between') ??
          t('documents.reading.all')
        }`
        const n = filterSectionNumber(f, sections)
        const body = (
          <>
            <ListFilter aria-hidden="true" />
            <span className="font-medium">{filterName(f)}</span>{' '}
            <span className="text-muted-foreground">{text}</span>
            {n !== undefined && (
              <span className="rounded bg-muted px-1.5 text-xs text-muted-foreground">
                {t('documents.pageFilters.scopeChip', { n })}
              </span>
            )}
          </>
        )
        return design || f.control ? (
          <Button
            key={f.id}
            variant="outline"
            className="min-h-11 min-w-11"
            title={t('documents.pageFilters.chipHint')}
            onClick={onOpen}
          >
            {body}
          </Button>
        ) : (
          <span
            key={f.id}
            className="inline-flex min-h-11 items-center gap-2 rounded-md border border-dashed px-3 text-sm"
            title={t('documents.pageFilters.fixedHint')}
          >
            {body}
          </span>
        )
      })}
      {design && (
        <Button variant="outline" className="min-h-11 min-w-11" onClick={onOpen}>
          <Plus aria-hidden="true" />
          <span className="max-xl:sr-only">{t('documents.pageFilters.add')}</span>
        </Button>
      )}
    </div>
  )
}
