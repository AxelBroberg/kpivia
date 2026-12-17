// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useTranslation } from 'react-i18next'

import type { components } from '@/api/schema.gen'
import { Badge } from '@/components/ui/badge'

type Freshness = components['schemas']['ResultFreshness']

/** "Extract, as of …" when a result came from an extract; nothing for live results. */
export function FreshnessBadge({ freshness }: { freshness?: Freshness }) {
  const { t } = useTranslation()
  if (freshness?.mode !== 'extract') return null
  const when = freshness.refreshedAt
    ? new Date(freshness.refreshedAt).toLocaleString(defaultLocale())
    : undefined
  return (
    <Badge variant="info">{when ? t('sql.extractAsOf', { time: when }) : t('sql.extract')}</Badge>
  )
}
