import { PivotTableView } from '../components/PivotTableView'
import type { ComponentVisualization } from '../visualization'

const pivotViz: ComponentVisualization = {
  type: 'pivot',
  kind: 'component',
  validate: (ctx) =>
    ctx.settings.measures?.[0] && (ctx.settings.pivotRows?.length || ctx.settings.dimension)
      ? []
      : ['Choose row columns and a value column.'],
  Component: PivotTableView,
}

export default pivotViz
