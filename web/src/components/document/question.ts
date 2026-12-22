// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Saved questions as documents: a question's query becomes a document query
 * (copied; the question is never touched), and its chart type picks the block.
 */

import type { Question, QuestionDefinition } from '@/api/content'

import {
  addBlock,
  addQuery,
  assignField,
  autoAssign,
  emptyDocument,
  type BlockSpec,
  type DocQuery,
  type DocumentDefinition,
  type ObjectInfo,
} from './model'

/** The document query a question holds, or undefined when it holds none a document can run. */
export function questionQuery(def: QuestionDefinition): DocQuery | undefined {
  if (def.kind === 'sql') {
    if (!def.dataSourceId || !def.sql) return undefined
    return { kind: 'sql', dataSourceId: def.dataSourceId, sql: def.sql }
  }
  const q = def.query
  if (!q || typeof q !== 'object') return undefined
  const measures = Array.isArray(q.measures) ? q.measures.filter((m) => typeof m === 'string') : []
  const dimensions = Array.isArray(q.dimensions) ? q.dimensions : []
  return {
    ...(structuredClone(q) as Record<string, unknown>),
    kind: 'semantic',
    measures,
    dimensions,
  }
}

/** The block kind for a question's chart type (kpi and number to a number cell). */
export function questionBlockSpec(def: QuestionDefinition): BlockSpec {
  const vis = def.visualisation ?? {}
  const type = typeof vis.type === 'string' ? vis.type : 'table'
  const settings = (vis.settings ?? vis) as Record<string, unknown>
  switch (type) {
    case 'bar':
      return { type: 'chart', kind: settings.orientation === 'horizontal' ? 'bar' : 'column' }
    case 'line':
    case 'area':
    case 'pie':
    case 'scatter':
    case 'waterfall':
      return { type: 'chart', kind: type }
    case 'combo':
      return { type: 'chart', kind: 'combined' }
    case 'kpi':
      return { type: 'cell', kind: 'number' }
    default:
      return { type: 'table', kind: 'vertical' }
  }
}

/** The result columns a semantic query produces: dimensions (with their grain) then measures. */
export function queryObjects(q: DocQuery): ObjectInfo[] {
  if (q.kind !== 'semantic') return []
  const dims = (q.dimensions ?? []).map((d) => ({
    name: d.grain ? `${d.field}__${d.grain}` : d.field,
    kind: 'dimension' as const,
  }))
  const measures = (q.measures ?? []).map((m) => ({ name: m, kind: 'measure' as const }))
  return [...dims, ...measures]
}

/** A one-query document: the query and one block of the given kind, with data where it is known. */
export function documentFromQuery(
  name: string,
  query: DocQuery,
  spec: BlockSpec = { type: 'table', kind: 'vertical' },
): DocumentDefinition | undefined {
  const withQuery = addQuery(emptyDocument(), name, query)
  if (!withQuery.id) return undefined
  const block = addBlock(withQuery.definition, 'r1', spec)
  if (!block.id) return withQuery.definition
  // SQL result columns are unknown until it runs: the block takes its data from the data panel.
  const objects = queryObjects(query)
  // A table made for you shows everything the query returns; take out what you
  // do not want. Charts start on one dimension and one measure.
  if (spec.type === 'table' && spec.kind === 'vertical') {
    const classify = () => undefined
    const { id: blockId } = block
    const { id: queryId } = withQuery
    return objects.reduce<DocumentDefinition>(
      (d, o) => assignField(d, 'r1', blockId, queryId, o.name, { classify }),
      block.definition,
    )
  }
  return autoAssign(block.definition, 'r1', block.id, withQuery.id, objects)
}

/** A one-query document for a question: its query, and one block of the matching kind with data. */
export function documentFromQuestion(question: Question): DocumentDefinition | undefined {
  const query = questionQuery(question.definition)
  if (!query) return undefined
  return documentFromQuery(question.name, query, questionBlockSpec(question.definition))
}
