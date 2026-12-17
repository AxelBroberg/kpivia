// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { CHART_KINDS, type DocumentBlock } from './model'
import { slotsFor, type SlotId } from './slots'

/** Chart kinds that can stack their series. */
export const STACKING_KINDS: ReadonlySet<string> = new Set(['column', 'bar', 'area'])

/** The chart kinds a chart block can be switched to without losing assigned data. */
export function compatibleChartKinds(
  block: Pick<DocumentBlock, 'type' | 'kind' | 'assignment'>,
): string[] {
  if (block.type !== 'chart') return []
  const used = (id: SlotId) => {
    const v = block.assignment?.[id]
    return Array.isArray(v) ? v.length : 0
  }
  return CHART_KINDS.filter((kind) => {
    if (kind === block.kind) return true
    const defs = slotsFor({ type: 'chart', kind })
    return (['category', 'series', 'values'] as const).every((id) => {
      const n = used(id)
      return n === 0 || (defs.find((d) => d.id === id)?.max ?? 0) >= n
    })
  })
}
