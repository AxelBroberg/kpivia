// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

type Schemas = components['schemas']

export type LineageKind = Schemas['LineageKind']
export type LineageNode = Schemas['LineageNode']
export type LineageEdge = Schemas['LineageEdge']
export type LineageGraph = Schemas['LineageGraph']
export type LineageImpact = Schemas['LineageImpact']

export const lineageKeys = {
  all: ['lineage'] as const,
  graph: (focus: string | undefined, up: number, down: number) =>
    [...lineageKeys.all, 'graph', focus ?? '', up, down] as const,
  impact: (node: string) => [...lineageKeys.all, 'impact', node] as const,
}

/** Node kinds in display order, upstream first. */
export const lineageKinds = [
  'datasource',
  'table',
  'column',
  'model',
  'dimension',
  'measure',
  'metric',
  'question',
  'dashboard',
  'extract',
  'alert',
  'subscription',
] as const satisfies readonly LineageKind[]

/** Node ID of an object, as the API expects it in `focus` and `node`. */
export const lineageNodeId = (kind: LineageKind, id: string) => `${kind}:${id}`

/** Without a focus the whole graph (no columns); with one, its neighbourhood. */
export const lineageGraphQueryOptions = (focus?: string, up = 2, down = 2) =>
  queryOptions({
    queryKey: lineageKeys.graph(focus, up, down),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/lineage', {
          params: { query: focus === undefined ? {} : { focus, up, down } },
          signal,
        }),
      ),
    retry: false,
  })

export const lineageImpactQueryOptions = (node: string) =>
  queryOptions({
    queryKey: lineageKeys.impact(node),
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/api/v1/lineage/impact', { params: { query: { node } }, signal })),
    retry: false,
  })

/** Nodes feeding `id` (upstream) and fed by it (downstream) one step away. */
export function neighbours(graph: LineageGraph, id: string) {
  const byId = new Map(graph.nodes.map((n) => [n.id, n]))
  const pick = (ids: string[]) =>
    ids.flatMap((x) => {
      const n = byId.get(x)
      return n ? [n] : []
    })
  return {
    dependsOn: pick(graph.edges.filter((e) => e.to === id).map((e) => e.from)),
    usedBy: pick(graph.edges.filter((e) => e.from === id).map((e) => e.to)),
  }
}

export type LineagePreview = Schemas['LineagePreview']

/** What saving `model` over the stored model would affect. Nothing is saved. */
export async function previewLineageChange(
  modelId: string,
  model: Schemas['SemanticModelDefinition'],
) {
  return unwrap(await api.POST('/api/v1/lineage/preview', { body: { modelId, model } }))
}
