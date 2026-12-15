import type { EChartsVisualization } from '../visualization'
import { buildCartesian, validateCartesian } from './cartesian'

const area: EChartsVisualization = {
  type: 'area',
  kind: 'echarts',
  validate: validateCartesian,
  buildOption: (ctx) => buildCartesian(ctx, 'area'),
}

export default area
