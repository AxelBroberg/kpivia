import type { EChartsVisualization } from '../visualization'
import { buildCartesian, validateCartesian } from './cartesian'

const bar: EChartsVisualization = {
  type: 'bar',
  kind: 'echarts',
  validate: validateCartesian,
  buildOption: (ctx) => buildCartesian(ctx, 'bar'),
}

export default bar
