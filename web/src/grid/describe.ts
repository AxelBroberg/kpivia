import type { TFunction } from 'i18next'

import type { GridStep } from './contract'

export function describeStep(s: GridStep, t: TFunction): string {
  switch (s.kind) {
    case 'filter':
      return s.op === 'blank' || s.op === 'notblank'
        ? t('grid.steps.filterBlank', { column: s.column, op: t(`grid.op.${s.op}`) })
        : t('grid.steps.filter', {
            column: s.column,
            op: t(`grid.op.${s.op}`),
            value: String(s.value ?? ''),
          })
    case 'sort':
      return t('grid.steps.sort', { column: s.column, dir: t(`grid.dir.${s.dir}`) })
    case 'formula':
      return t('grid.steps.formula', { name: s.name, formula: s.formula })
    case 'bucket':
      return t('grid.steps.bucket', { column: s.column, name: s.name })
    case 'group':
      return t('grid.steps.group', { column: s.column, name: s.name })
    case 'cases':
      return t('grid.steps.cases', { name: s.name })
    case 'summarize': {
      const aggregates = s.aggregates.map((a) => a.as).join(', ')
      return s.by.length
        ? t('grid.steps.summarize', { aggregates, by: s.by.join(', ') })
        : t('grid.steps.summarizeAll', { aggregates })
    }
    case 'topn':
      return s.by
        ? t('grid.steps.topnBy', {
            dir: t(`grid.dir.${s.dir}`),
            n: s.n,
            column: s.column,
            by: s.by,
          })
        : t('grid.steps.topn', { dir: t(`grid.dir.${s.dir}`), n: s.n, column: s.column })
    case 'quick':
      return t('grid.steps.quick', {
        name: s.name,
        calc: t(`grid.quick.${s.calc}`),
        column: s.column,
      })
    case 'hide':
      return t('grid.steps.hide', { column: s.column })
    case 'pivot':
      return t('grid.steps.pivot', {
        value: `${t(`grid.agg.${s.value.fn}`)} ${s.value.column}`,
        rows: s.rows.join(', '),
        columns: s.columns.join(', ') || '—',
      })
  }
}
