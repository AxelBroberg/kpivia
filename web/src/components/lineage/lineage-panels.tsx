// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import {
  type LineageGraph,
  type LineageImpact,
  type LineageNode,
  lineageImpactQueryOptions,
  lineageKinds,
} from '@/api/lineage'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'

import { QualityBadges } from './quality'

function NodeLink({ node }: { node: LineageNode }) {
  const { t } = useTranslation()
  return (
    <Link
      to="/lineage"
      search={{ focus: node.id }}
      className="flex items-baseline gap-2 rounded-md px-2 py-1 text-sm hover:bg-accent"
    >
      <span className="shrink-0 text-xs text-muted-foreground">
        {t(`lineage.kinds.${node.kind}`)}
      </span>
      <span className="truncate font-medium">{node.name}</span>
      <QualityBadges node={node} />
    </Link>
  )
}

interface NodeListProps {
  title: string
  empty: string
  nodes: LineageNode[]
}

/** A "depends on" or "used by" list; each entry refocuses the graph. */
export function NodeList({ title, empty, nodes }: NodeListProps) {
  return (
    <section className="rounded-xl border bg-card p-4">
      <h2 className="mb-2 text-sm font-semibold">{title}</h2>
      {nodes.length === 0 ? (
        <p className="text-sm text-muted-foreground">{empty}</p>
      ) : (
        <ul className="space-y-0.5">
          {nodes.map((n) => (
            <li key={n.id}>
              <NodeLink node={n} />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function Confidence({ confidence, score }: { confidence: 'exact' | 'best_effort'; score: number }) {
  const { t } = useTranslation()
  if (confidence === 'exact') return null
  return (
    <Badge variant="warning" title={t('lineage.bestEffortHint')}>
      {t('lineage.bestEffort', { percent: Math.round(score * 100) })}
    </Badge>
  )
}

function ImpactBody({ impact }: { impact: LineageImpact }) {
  const { t } = useTranslation()
  if (impact.affected.length === 0)
    return <p className="text-sm text-muted-foreground">{t('lineage.impactNone')}</p>
  return (
    <>
      <p className="mb-3 flex flex-wrap gap-1.5 text-sm">
        {lineageKinds.flatMap((k) => {
          const n = impact.counts[k]
          return n
            ? [
                <Badge
                  key={k}
                  variant="secondary"
                >{`${String(n)} ${t(`lineage.kindsPlural.${k}`, { count: n })}`}</Badge>,
              ]
            : []
        })}
      </p>
      <ul className="space-y-0.5">
        {impact.affected.map((a) => (
          <li key={a.node.id} className="flex items-center gap-2">
            <div className="min-w-0 flex-1">
              <NodeLink node={a.node} />
            </div>
            <span className="shrink-0 text-xs text-muted-foreground">
              {t('lineage.distance', { count: a.distance })}
            </span>
            <Confidence confidence={a.confidence} score={a.score} />
          </li>
        ))}
      </ul>
    </>
  )
}

/** What would be affected by changing the node: everything downstream. */
export function ImpactPanel({ node }: { node: string }) {
  const { t } = useTranslation()
  const impact = useQuery(lineageImpactQueryOptions(node))
  return (
    <section className="rounded-xl border bg-card p-4">
      <h2 className="text-sm font-semibold">{t('lineage.impactTitle')}</h2>
      <p className="mb-3 text-xs text-muted-foreground">{t('lineage.impactHint')}</p>
      {impact.isPending && <Skeleton className="h-16 w-full" />}
      {impact.isError && <p className="text-sm text-destructive">{t('lineage.error')}</p>}
      {impact.data && <ImpactBody impact={impact.data} />}
    </section>
  )
}

/** Direct neighbours of `focus` in `graph`, as two lists. */
export function NeighbourPanels({ graph, focus }: { graph: LineageGraph; focus: string }) {
  const { t } = useTranslation()
  const dependsOn = graph.edges.filter((e) => e.to === focus).map((e) => e.from)
  const usedBy = graph.edges.filter((e) => e.from === focus).map((e) => e.to)
  const pick = (ids: string[]) => graph.nodes.filter((n) => ids.includes(n.id))
  return (
    <div className="grid gap-4 md:grid-cols-2">
      <NodeList
        title={t('lineage.dependsOn')}
        empty={t('lineage.dependsOnNone')}
        nodes={pick(dependsOn)}
      />
      <NodeList title={t('lineage.usedBy')} empty={t('lineage.usedByNone')} nodes={pick(usedBy)} />
    </div>
  )
}
