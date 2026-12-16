// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import type { LineageNode } from '@/api/lineage'

type Variant = 'success' | 'warning' | 'destructive'

export interface Label {
  key: string
  text: string
  variant: Variant
}

/** The trust signals of a node as short labels, most serious first. */
export function useQualityLabels(node: LineageNode): Label[] {
  const { t } = useTranslation()
  const q = node.quality
  if (!q) return []
  const out: Label[] = []
  if (q.deprecated)
    out.push({ key: 'deprecated', text: t('lineage.signals.deprecated'), variant: 'destructive' })
  if (q.stale)
    out.push({
      key: 'stale',
      text: q.staleReason
        ? t(`lineage.signals.stale_${q.staleReason}`)
        : t('lineage.signals.stale'),
      variant: 'warning',
    })
  if ((q.deprecatedUpstream?.length ?? 0) > 0)
    out.push({
      key: 'builtOnDeprecated',
      text: t('lineage.signals.builtOnDeprecated'),
      variant: 'warning',
    })
  if ((q.staleUpstream?.length ?? 0) > 0)
    out.push({ key: 'builtOnStale', text: t('lineage.signals.builtOnStale'), variant: 'warning' })
  if (q.certified)
    out.push({ key: 'certified', text: t('lineage.signals.certified'), variant: 'success' })
  return out
}
