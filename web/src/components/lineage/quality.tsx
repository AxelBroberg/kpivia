// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import type { LineageGraph, LineageNode } from '@/api/lineage'
import { Badge } from '@/components/ui/badge'
import { formatDateTime } from '@/lib/format-time'

import { useQualityLabels } from './use-quality-labels'

/** Badges for the trust signals of a node; nothing when there are none. */
export function QualityBadges({ node }: { node: LineageNode }) {
  const labels = useQualityLabels(node)
  if (labels.length === 0) return null
  return (
    <span className="inline-flex flex-wrap gap-1">
      {labels.map((l) => (
        <Badge key={l.key} variant={l.variant}>
          {l.text}
        </Badge>
      ))}
    </span>
  )
}

/** Facts behind the badges: what it is built on, when it changed or loaded. */
export function QualityDetails({ node, graph }: { node: LineageNode; graph: LineageGraph }) {
  const { t, i18n } = useTranslation()
  const q = node.quality
  if (!q) return null
  const name = (id: string) => graph.nodes.find((n) => n.id === id)?.name
  const names = (ids: string[] | undefined) =>
    (ids ?? []).flatMap((id) => {
      const n = name(id)
      return n ? [n] : []
    })
  const lines: string[] = []
  const dep = names(q.deprecatedUpstream)
  if (dep.length > 0) lines.push(t('lineage.signals.deprecatedSources', { names: dep.join(', ') }))
  const stale = names(q.staleUpstream)
  if (stale.length > 0) lines.push(t('lineage.signals.staleSources', { names: stale.join(', ') }))
  if (q.contact) lines.push(t('lineage.signals.contact', { name: q.contact }))
  if (q.refreshedAt)
    lines.push(
      t('lineage.signals.refreshedAt', { when: formatDateTime(q.refreshedAt, i18n.language) }),
    )
  if (q.changedAt)
    lines.push(t('lineage.signals.changedAt', { when: formatDateTime(q.changedAt, i18n.language) }))
  if (lines.length === 0) return null
  return (
    <ul className="space-y-0.5 text-sm text-muted-foreground">
      {lines.map((l) => (
        <li key={l}>{l}</li>
      ))}
    </ul>
  )
}
