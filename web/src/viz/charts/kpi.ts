import { KpiCard } from '../components/KpiCard'
import type { ComponentVisualization } from '../visualization'

const kpi: ComponentVisualization = {
  type: 'kpi',
  kind: 'component',
  validate: (ctx) => (ctx.settings.measures?.[0] ? [] : ['Choose a value column.']),
  Component: KpiCard,
}

export default kpi
