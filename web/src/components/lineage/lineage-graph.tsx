// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import type { LineageGraph as Graph, LineageNode } from '@/api/lineage'
import { cn } from '@/lib/utils'

import { layoutGraph, NODE_H, NODE_W } from './layout'
import { useQualityLabels } from './use-quality-labels'

interface LineageGraphProps {
  graph: Graph
  focus?: string
  onSelect: (node: LineageNode) => void
}

/**
 * The graph as columns of nodes (sources to consumers) joined by curves.
 * Dashed curves are best-effort edges from parsed SQL. Nodes are buttons, so
 * the graph can be used from the keyboard; the curves are decoration.
 */
export function LineageGraph({ graph, focus, onSelect }: LineageGraphProps) {
  const { t } = useTranslation()
  const layout = layoutGraph(graph.nodes, graph.edges)
  return (
    <div className="overflow-x-auto rounded-xl border bg-card p-4">
      <div
        role="group"
        aria-label={t('lineage.graphLabel')}
        className="relative"
        style={{ width: layout.width, height: layout.height }}
      >
        <svg
          aria-hidden="true"
          width={layout.width}
          height={layout.height}
          className="pointer-events-none absolute inset-0 text-muted-foreground"
        >
          {layout.paths.map(({ edge, d }) => {
            const touches = focus !== undefined && (edge.from === focus || edge.to === focus)
            return (
              <path
                key={`${edge.from}>${edge.to}>${edge.relation}`}
                d={d}
                fill="none"
                stroke="currentColor"
                strokeWidth={touches ? 2 : 1}
                strokeOpacity={touches ? 0.9 : 0.4}
                strokeDasharray={edge.confidence === 'best_effort' ? '5 4' : undefined}
              />
            )
          })}
        </svg>
        {layout.nodes.map(({ node, x, y }) => (
          <GraphNode key={node.id} node={node} x={x} y={y} focus={focus} onSelect={onSelect} />
        ))}
      </div>
    </div>
  )
}

function GraphNode({
  node,
  x,
  y,
  focus,
  onSelect,
}: {
  node: LineageNode
  x: number
  y: number
  focus?: string
  onSelect: (node: LineageNode) => void
}) {
  const { t } = useTranslation()
  const labels = useQualityLabels(node)
  const kind = t(`lineage.kinds.${node.kind}`)
  const flags = labels.map((l) => l.text).join(', ')
  const serious = labels.some((l) => l.variant !== 'success')
  return (
    <button
      type="button"
      onClick={() => {
        onSelect(node)
      }}
      aria-current={node.id === focus ? 'true' : undefined}
      aria-label={flags ? `${kind}: ${node.name} (${flags})` : `${kind}: ${node.name}`}
      className={cn(
        'absolute flex flex-col justify-center rounded-lg border bg-background px-3 text-left text-sm shadow-xs transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
        node.id === focus && 'border-brand bg-brand-subtle',
        serious && 'border-warning/60',
      )}
      style={{ left: x, top: y, width: NODE_W, height: NODE_H }}
    >
      <span className="truncate text-[11px] leading-tight text-muted-foreground">
        {flags ? `${kind} · ${flags}` : kind}
      </span>
      <span className="truncate leading-tight font-medium">{node.name}</span>
    </button>
  )
}
