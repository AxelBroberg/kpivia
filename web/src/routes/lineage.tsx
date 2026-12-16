// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { Network } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import {
  type LineageKind,
  lineageGraphQueryOptions,
  type LineageNode,
  lineageKinds,
} from '@/api/lineage'
import { LineageGraph } from '@/components/lineage/lineage-graph'
import { ImpactPanel, NeighbourPanels } from '@/components/lineage/lineage-panels'
import { QualityBadges, QualityDetails } from '@/components/lineage/quality'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'

export const Route = createFileRoute('/lineage')({
  validateSearch: (search: Record<string, unknown>): { focus?: string } =>
    typeof search.focus === 'string' && search.focus !== '' ? { focus: search.focus } : {},
  component: LineagePage,
})

function LineagePage() {
  const { t } = useTranslation()
  const { focus } = Route.useSearch()
  const navigate = useNavigate()
  const select = (node: LineageNode) => {
    void navigate({ to: '/lineage', search: { focus: node.id } })
  }
  return (
    <>
      <PageHeader
        title={t('lineage.title')}
        description={t('lineage.description')}
        actions={
          focus ? (
            <Button
              variant="outline"
              onClick={() => {
                void navigate({ to: '/lineage', search: {} })
              }}
            >
              {t('lineage.showAll')}
            </Button>
          ) : undefined
        }
      />
      {focus ? <FocusView focus={focus} onSelect={select} /> : <Overview onSelect={select} />}
    </>
  )
}

function Notice({ error }: { error: unknown }) {
  const { t } = useTranslation()
  if (error instanceof ApiError && error.status === 404)
    return (
      <EmptyState icon={Network} title={t('lineage.notFound')}>
        {t('lineage.notFoundHint')}
      </EmptyState>
    )
  if (error instanceof ApiError && error.status === 403)
    return <EmptyState icon={Network} title={t('lineage.forbidden')} />
  return <EmptyState icon={Network} title={t('lineage.error')} />
}

function FocusView({ focus, onSelect }: { focus: string; onSelect: (n: LineageNode) => void }) {
  const { t } = useTranslation()
  const graph = useQuery(lineageGraphQueryOptions(focus))
  if (graph.isPending) return <Skeleton className="h-96 w-full" />
  if (graph.isError) return <Notice error={graph.error} />
  const node = graph.data.nodes.find((n) => n.id === focus)
  return (
    <div className="space-y-4">
      {node && (
        <div className="space-y-2">
          <h2 className="text-lg font-semibold">
            {t(`lineage.kinds.${node.kind}`)}: {node.name}
          </h2>
          <QualityBadges node={node} />
          <QualityDetails node={node} graph={graph.data} />
        </div>
      )}
      <p className="text-xs text-muted-foreground">{t('lineage.legend')}</p>
      <LineageGraph graph={graph.data} focus={focus} onSelect={onSelect} />
      <NeighbourPanels graph={graph.data} focus={focus} />
      <ImpactPanel node={focus} />
    </div>
  )
}

function Overview({ onSelect }: { onSelect: (n: LineageNode) => void }) {
  const { t } = useTranslation()
  const graph = useQuery(lineageGraphQueryOptions())
  const [query, setQuery] = useState('')
  const [kind, setKind] = useState<LineageKind | 'all'>('all')
  if (graph.isPending) return <Skeleton className="h-96 w-full" />
  if (graph.isError) return <Notice error={graph.error} />
  if (graph.data.nodes.length === 0)
    return (
      <EmptyState icon={Network} title={t('lineage.empty')}>
        {t('lineage.emptyHint')}
      </EmptyState>
    )
  const q = query.trim().toLowerCase()
  const nodes = graph.data.nodes.filter(
    (n) => (kind === 'all' || n.kind === kind) && (q === '' || n.name.toLowerCase().includes(q)),
  )
  const present = lineageKinds.filter((k) => graph.data.nodes.some((n) => n.kind === k))
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Input
          type="search"
          aria-label={t('lineage.search')}
          placeholder={t('lineage.search')}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
          }}
          className="max-w-xs"
        />
        <Button
          size="sm"
          variant={kind === 'all' ? 'default' : 'outline'}
          aria-pressed={kind === 'all'}
          onClick={() => {
            setKind('all')
          }}
        >
          {t('lineage.allKinds')}
        </Button>
        {present.map((k) => (
          <Button
            key={k}
            size="sm"
            variant={kind === k ? 'default' : 'outline'}
            aria-pressed={kind === k}
            onClick={() => {
              setKind(k)
            }}
          >
            {t(`lineage.kindsPlural.${k}`, { count: 2 })}
          </Button>
        ))}
      </div>
      {graph.data.truncated && <p className="text-sm text-warning">{t('lineage.truncated')}</p>}
      <p className="text-sm text-muted-foreground">{t('lineage.pick')}</p>
      <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {nodes.map((n) => (
          <li key={n.id}>
            <button
              type="button"
              onClick={() => {
                onSelect(n)
              }}
              className="flex w-full flex-col rounded-lg border bg-card px-3 py-2 text-left text-sm hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            >
              <span className="text-xs text-muted-foreground">{t(`lineage.kinds.${n.kind}`)}</span>
              <span className="truncate font-medium">{n.name}</span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  )
}
