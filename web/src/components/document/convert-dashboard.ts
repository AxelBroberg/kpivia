// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * "Convert to document" on a dashboard: reads the questions its cards use,
 * converts (from-dashboard.ts) and creates a NEW document through the
 * ordinary create endpoint, so the caller's own permissions apply there. The
 * dashboard is not changed. Loaded on demand from the dashboard page.
 */

import type { QueryClient } from '@tanstack/react-query'
import type { TFunction } from 'i18next'

import { createDocument, type Document } from '@/api/documents'
import { questionOptions, type Dashboard, type Question } from '@/api/dashboards'

import { dashboardToDocument, type Conversion, type SkippedCard } from './from-dashboard'

export interface Converted {
  document: Document
  conversion: Conversion
}

/** The text of the note a report carries about the cards that were not converted. */
export function skippedNote(t: TFunction, skipped: readonly SkippedCard[]): string {
  const list = skipped
    .map((s) =>
      t('documents.convert.skippedItem', {
        title: s.title || t('documents.convert.untitled'),
        reason: t(`documents.convert.reason.${s.reason}`),
      }),
    )
    .join('; ')
  return t('documents.convert.note', { list })
}

export async function convertDashboard(args: {
  dashboard: Dashboard
  canAuthorSql: boolean
  queryClient: QueryClient
  t: TFunction
}): Promise<Converted> {
  const { dashboard, canAuthorSql, queryClient, t } = args
  const ids = [
    ...new Set(
      dashboard.definition.cards.flatMap((c) =>
        c.type === 'question' && c.questionId ? [c.questionId] : [],
      ),
    ),
  ]
  const questions = new Map<string, Question | undefined>(
    await Promise.all(
      ids.map(
        async (id) =>
          [id, await queryClient.query(questionOptions(id)).catch(() => undefined)] as const,
      ),
    ),
  )
  const conversion = dashboardToDocument({
    dashboard: dashboard.definition,
    questions,
    canAuthorSql,
    note: (skipped) => skippedNote(t, skipped),
  })
  const name = t('documents.convert.name', { name: dashboard.name }).slice(0, 200)
  const document = await createDocument(name, conversion.definition)
  await queryClient.invalidateQueries({ queryKey: ['content', 'document'] })
  return { document, conversion }
}
