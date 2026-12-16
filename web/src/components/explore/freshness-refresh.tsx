// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { components } from '@/api/schema.gen'
import { Button } from '@/components/ui/button'

import { useExtractRefresh } from './use-extract-refresh'

type Freshness = components['schemas']['ResultFreshness']

/** A small "refresh data" button next to the freshness badge. */
export function FreshnessRefresh({ freshness }: { freshness?: Freshness }) {
  const { t } = useTranslation()
  const { denied, pending, refresh } = useExtractRefresh()
  const id = freshness?.extractId
  if (freshness?.mode !== 'extract' || !id || denied) return null
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      disabled={pending}
      onClick={() => {
        refresh([id])
      }}
    >
      <RefreshCw aria-hidden="true" />
      {t('extracts.refreshData')}
    </Button>
  )
}
