// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { VizSettings, VizType } from '@/viz/settings'

import { assignedFields, findQuery, type DocumentBlock, type DocumentDefinition } from './model'

interface Mapping {
  type: VizType
  settings?: VizSettings
}

/** How a block kind shows data; kinds not listed stay placeholders for now. */
export function vizFor(block: Pick<DocumentBlock, 'type' | 'kind'>): Mapping | undefined {
  if (block.type === 'table') return block.kind === 'vertical' ? { type: 'table' } : undefined
  if (block.type !== 'chart') return undefined
  switch (block.kind) {
    case 'column':
      return { type: 'bar', settings: { orientation: 'vertical' } }
    case 'bar':
      return { type: 'bar', settings: { orientation: 'horizontal' } }
    case 'line':
      return { type: 'line' }
    case 'area':
      return { type: 'area' }
    case 'pie':
      return { type: 'pie' }
    default:
      return undefined
  }
}

/** Whether the canvas draws real data for this block instead of its placeholder. */
export const showsData = (d: DocumentDefinition, b: DocumentBlock) =>
  Boolean(b.queryId && findQuery(d, b.queryId) && assignedFields(b).length > 0 && vizFor(b))
