// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { LineageEdge, LineageKind, LineageNode } from '@/api/lineage'

/** Columns of the graph, upstream first. */
export const columnOf: Record<LineageKind, number> = {
  datasource: 0,
  table: 0,
  column: 0,
  model: 1,
  dimension: 2,
  measure: 2,
  metric: 2,
  question: 3,
  dashboard: 4,
  extract: 4,
  alert: 4,
  subscription: 4,
}

export const NODE_W = 208
export const NODE_H = 44
const COL_GAP = 72
const ROW_GAP = 10
const LOOP = 36

export interface Placed {
  node: LineageNode
  x: number
  y: number
}

export interface Path {
  edge: LineageEdge
  d: string
}

export interface Layout {
  width: number
  height: number
  nodes: Placed[]
  paths: Path[]
}

/** Places nodes in kind columns (order as given) and routes the edges. */
export function layoutGraph(nodes: LineageNode[], edges: LineageEdge[]): Layout {
  const rows = [0, 0, 0, 0, 0]
  const at = new Map<string, Placed>()
  const placed: Placed[] = []
  for (const node of nodes) {
    const col = columnOf[node.kind]
    const row = rows[col] ?? 0
    rows[col] = row + 1
    const p = { node, x: col * (NODE_W + COL_GAP), y: row * (NODE_H + ROW_GAP) }
    at.set(node.id, p)
    placed.push(p)
  }
  const paths: Path[] = []
  for (const edge of edges) {
    const a = at.get(edge.from)
    const b = at.get(edge.to)
    if (!a || !b) continue
    const y1 = a.y + NODE_H / 2
    const y2 = b.y + NODE_H / 2
    let d: string
    if (a.x === b.x) {
      const x = a.x + NODE_W
      d = `M${String(x)},${String(y1)} C${String(x + LOOP)},${String(y1)} ${String(x + LOOP)},${String(y2)} ${String(x)},${String(y2)}`
    } else {
      const x1 = a.x + NODE_W
      const x2 = b.x
      const mid = (x1 + x2) / 2
      d = `M${String(x1)},${String(y1)} C${String(mid)},${String(y1)} ${String(mid)},${String(y2)} ${String(x2)},${String(y2)}`
    }
    paths.push({ edge, d })
  }
  return {
    width: 5 * NODE_W + 4 * COL_GAP,
    height: Math.max(1, ...rows) * (NODE_H + ROW_GAP),
    nodes: placed,
    paths,
  }
}
