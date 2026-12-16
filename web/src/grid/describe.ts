// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { TFunction } from 'i18next'

import type { GridStep } from './contract'

/** One plain-language line per step, for the history panel. */
export function describeStep(s: GridStep, t: TFunction): string {
  if (s.label) return s.label
  switch (s.op) {
    case 'formula':
      return t('grid.steps.formula', {
        name: s.formula?.name ?? '',
        formula: s.formula?.expression ?? '',
      })
    case 'filter':
      return t('grid.steps.filter', { expression: s.filter?.expression ?? '' })
    case 'group': {
      const aggregates = (s.group?.aggregates ?? []).map((a) => a.name).join(', ')
      const by = (s.group?.by ?? []).join(', ')
      return by
        ? t('grid.steps.summarize', { aggregates, by })
        : t('grid.steps.summarizeAll', { aggregates })
    }
    case 'bucket':
      return t('grid.steps.bucket', { column: s.bucket?.column ?? '', name: s.bucket?.name ?? '' })
    case 'keepGroups':
      return t('grid.steps.keepGroups', {
        by: (s.keepGroups?.by ?? []).join(', '),
        condition: s.keepGroups?.condition ?? '',
      })
    case 'topN': {
      const n = s.topN
      const dir = t(n?.ascending ? 'grid.dir.bottom' : 'grid.dir.top')
      return n?.by?.length
        ? t('grid.steps.topnBy', { dir, n: n.n, column: n.rankBy, by: n.by.join(', ') })
        : t('grid.steps.topn', { dir, n: n?.n ?? 0, column: n?.rankBy ?? '' })
    }
    case 'select':
      return t('grid.steps.select', { count: s.select?.columns.length ?? 0 })
    case 'pivot':
      return t('grid.steps.pivotBy', {
        values: (s.pivot?.values ?? []).map((v) => v.name).join(', '),
        rows: (s.pivot?.rows ?? []).join(', '),
        columns: (s.pivot?.columns ?? []).join(', '),
      })
  }
}
